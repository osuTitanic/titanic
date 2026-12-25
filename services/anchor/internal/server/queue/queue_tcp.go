package queue

import (
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// Starting size of the queue, and the smallest size it will shrink back to
	queueCapacity = 16

	// Max bytes allowed in the queue before disconnecting a slow client
	maxQueueSize = 2 * 1024 * 1024 // ~2 MB

	// Max number of packets sent to the socket at once
	writeBatchSize = 64

	// How long a write can take before disconnecting a stuck client
	writeTimeout = 15 * time.Second

	// How long we wait to send leftover packets after `Close` is called
	closeFlushTimeout = 2 * time.Second
)

// TcpAdapter combines a net.Conn with a Queue and a dedicated writer goroutine.
type TcpAdapter struct {
	conn  net.Conn
	queue *Queue

	closed    atomic.Bool
	closeOnce sync.Once
	abortOnce sync.Once
	done      chan struct{}
}

func NewTcpAdapter(conn net.Conn) *TcpAdapter {
	adapter := &TcpAdapter{
		conn:  conn,
		queue: New(queueCapacity),
		done:  make(chan struct{}),
	}
	go adapter.worker()
	return adapter
}

func (adapter *TcpAdapter) Read(p []byte) (int, error) {
	if adapter.closed.Load() {
		return 0, net.ErrClosed
	}

	n, err := adapter.conn.Read(p)
	if err != nil && adapter.closed.Load() {
		return n, net.ErrClosed
	}
	return n, err
}

func (adapter *TcpAdapter) Write(p []byte) (int, error) {
	if adapter.closed.Load() {
		return 0, net.ErrClosed
	}
	if len(p) > maxQueueSize {
		adapter.abort()
		return 0, errors.New("send queue full")
	}

	n, err := adapter.queue.Write(p)
	if err != nil {
		return 0, net.ErrClosed
	}

	if adapter.queue.Size() > maxQueueSize {
		adapter.abort()
		return 0, errors.New("send queue full")
	}
	return n, nil
}

func (adapter *TcpAdapter) Close() error {
	adapter.closeOnce.Do(func() {
		adapter.closed.Store(true)
		adapter.queue.CloseGraceful()
		adapter.conn.SetReadDeadline(time.Now())
		adapter.conn.SetWriteDeadline(time.Now().Add(closeFlushTimeout))
	})
	return nil
}

// abort nukes the connection immediately without waiting to flush queued data
func (adapter *TcpAdapter) abort() {
	adapter.abortOnce.Do(func() {
		adapter.closed.Store(true)
		adapter.queue.Close()
		adapter.conn.Close()
	})
}

func (adapter *TcpAdapter) worker() {
	defer func() {
		adapter.queue.Close()
		adapter.conn.Close()
		close(adapter.done)
	}()

	buffers := make(net.Buffers, writeBatchSize)

	for adapter.queue.Wait() {
		for {
			n, ok := adapter.queue.RemoveManyIntoShrink(buffers, -1)
			if !ok {
				break
			}

			err := adapter.flush(buffers[:n])

			// release references to sent byte slices before the next wait
			clear(buffers[:n])

			if err != nil {
				adapter.abort()
				return
			}
		}
	}
}

func (adapter *TcpAdapter) flush(buffers net.Buffers) error {
	timeout := writeTimeout

	if adapter.closed.Load() {
		// connection has been closed. leave a bit of room to write remaining packets.
		timeout = closeFlushTimeout
	}

	if err := adapter.conn.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}

	_, err := buffers.WriteTo(adapter.conn)
	return err
}
