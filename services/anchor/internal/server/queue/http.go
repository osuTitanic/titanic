package queue

import (
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
)

// HttpAdapter combines a http request & response, and a
// packet queue into a single io.ReadWriteCloser
type HttpAdapter struct {
	queue  *Queue
	reader io.ReadCloser
	writer io.Writer

	reqMu   sync.Mutex
	closeMu sync.Mutex

	closed  atomic.Bool
	onClose func()
}

func NewHttpAdapter() *HttpAdapter {
	return &HttpAdapter{queue: New(queueCapacity)}
}

// SetOnClose registers a callback that runs once when the adapter is closed
func (adapter *HttpAdapter) SetOnClose(onClose func()) {
	adapter.closeMu.Lock()
	adapter.onClose = onClose
	adapter.closeMu.Unlock()
	// TODO: Should we call onClose() if the connection has already been closed?
}

// Attach sets a new http request body & response writer to this adapter
func (adapter *HttpAdapter) Attach(body io.ReadCloser, writer io.Writer) {
	adapter.reqMu.Lock() // <- locked until Flush() is called by any request
	adapter.reader = body
	adapter.writer = writer
}

// Flush writes all queued packets to the active response writer
func (adapter *HttpAdapter) Flush() error {
	var writeErr error
	var batch [writeBatchSize][]byte

	if adapter.writer != nil {
		for {
			n, ok := adapter.queue.RemoveManyIntoShrink(batch[:], -1)
			if !ok {
				break
			}

			for i := range n {
				if writeErr == nil {
					_, writeErr = adapter.writer.Write(batch[i])
				}
				batch[i] = nil
			}

			if writeErr != nil {
				break
			}
		}
	}

	// Close the request body & prepare for our next request
	if adapter.reader != nil {
		adapter.reader.Close()
	}
	adapter.reader = nil
	adapter.writer = nil
	adapter.reqMu.Unlock() // <- unlock the mutex for our next request

	return writeErr
}

// Read reads incoming bytes from the current http request body
func (adapter *HttpAdapter) Read(p []byte) (int, error) {
	if adapter.closed.Load() {
		return 0, net.ErrClosed
	}
	if adapter.reader == nil {
		return 0, io.EOF
	}
	return adapter.reader.Read(p)
}

// Write queues bytes to be sent on the current (or next) http response
func (adapter *HttpAdapter) Write(p []byte) (int, error) {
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

// Close stops new writes but keeps currently queued packets so the client
// can still receive them on a final poll, e.g. for login error messages
func (adapter *HttpAdapter) Close() error {
	adapter.closeMu.Lock()

	if adapter.closed.Swap(true) {
		// Request was already closed previously
		adapter.closeMu.Unlock()
		return nil
	}
	adapter.queue.CloseGraceful()

	fn := adapter.onClose
	adapter.onClose = nil

	adapter.closeMu.Unlock()

	if fn != nil {
		fn()
	}
	return nil
}

// Discard closes the queue and drops any remaining unsent packets
func (adapter *HttpAdapter) Discard() {
	adapter.closed.Store(true)
	adapter.queue.Close()
}

// Closed returns whether Close() / Discard() has been called
func (adapter *HttpAdapter) Closed() bool {
	return adapter.closed.Load()
}

// HasPending returns whether there are queued packets waiting to be flushed
func (adapter *HttpAdapter) HasPending() bool {
	return adapter.queue.Len() > 0
}

// abort nukes everything immediately when a slow client fills up the queue
func (adapter *HttpAdapter) abort() {
	adapter.queue.Close()
	go adapter.Close()
}
