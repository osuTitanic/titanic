package batcher

import (
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const (
	DefaultMaxBatch      = 100
	DefaultWriteInterval = 250 * time.Millisecond
	DefaultBufferSize    = 4096
)

type Options[T any] struct {
	Name          string
	MaxBatch      int // max size of each batch that will be written
	BufferSize    int // size of the channel
	WriteInterval time.Duration
}

// Batcher buffers items of type T and flushes them asynchronously in batches.
// This is useful for database writes that may be offloaded into batches.
type Batcher[T any] struct {
	name          string
	maxBatch      int
	writeInterval time.Duration
	writeFnBatch  func([]T) error
	writeFnSingle func(T) error
	logger        *slog.Logger

	mu      sync.RWMutex
	closed  bool
	items   chan T
	writeCh chan chan struct{}
	wg      sync.WaitGroup
}

func New[T any](writeFnBatch func([]T) error, writeFnSingle func(T) error, opts Options[T]) *Batcher[T] {
	if writeFnBatch == nil {
		panic("writeFnBatch is nil")
	}
	if writeFnSingle == nil {
		panic("writeFnSingle is nil")
	}

	name := opts.Name
	loggerName := fmt.Sprintf("Batcher/%s", name)
	if name == "" {
		name = "Default"
		loggerName = "Batcher"
	}
	logger := slog.Default().With("component", loggerName)

	maxBatch := opts.MaxBatch
	if maxBatch <= 0 {
		maxBatch = DefaultMaxBatch
	}
	bufferSize := opts.BufferSize
	if bufferSize <= 0 {
		bufferSize = DefaultBufferSize
	}
	writeInterval := opts.WriteInterval
	if writeInterval <= 0 {
		writeInterval = DefaultWriteInterval
	}

	b := &Batcher[T]{
		name:          name,
		maxBatch:      maxBatch,
		writeInterval: writeInterval,
		writeFnBatch:  writeFnBatch,
		writeFnSingle: writeFnSingle,
		logger:        logger,
		items:         make(chan T, bufferSize),
		writeCh:       make(chan chan struct{}),
	}

	b.wg.Add(1)
	go b.run()
	return b
}

// Push enqueues an item for batched writes, and returns true if the item was accepted.
func (b *Batcher[T]) Push(item T) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.closed {
		b.logger.Debug("Batcher closed, dropping item")
		return false
	}

	select {
	case b.items <- item:
		b.logger.Debug("Item queued")
		return true
	default:
		b.logger.Warn("Batch buffer full, dropping item")
		return false
	}
}

// Write writes all items currently queued in the batcher.
func (b *Batcher[T]) Write() {
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return
	}

	done := make(chan struct{})
	b.writeCh <- done
	b.mu.RUnlock()

	<-done
}

// Close stops accepting new items, writes all remaining
// items, and waits until the background worker exits.
func (b *Batcher[T]) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}

	b.closed = true
	close(b.items)
	b.mu.Unlock()
	b.wg.Wait()
}

func (b *Batcher[T]) run() {
	defer b.wg.Done()

	ticker := time.NewTicker(b.writeInterval)
	defer ticker.Stop()

	batch := make([]T, 0, b.maxBatch)
	write := func() {
		if len(batch) == 0 {
			return
		}

		toFlush := batch // copy the batch
		batch = make([]T, 0, b.maxBatch)
		b.doWrite(toFlush)
	}

	drainQueued := func() {
		for {
			select {
			case item, ok := <-b.items:
				if !ok {
					write()
					return
				}

				batch = append(batch, item)
				if len(batch) >= b.maxBatch {
					write()
				}
			default:
				write()
				return
			}
		}
	}

	for {
		select {
		case item, ok := <-b.items:
			if !ok {
				write()
				return
			}

			batch = append(batch, item)
			if len(batch) >= b.maxBatch {
				write()
			}
		case <-ticker.C:
			write()
		case done := <-b.writeCh:
			drainQueued()
			close(done)
		}
	}
}

func (b *Batcher[T]) doWrite(batch []T) {
	if err := b.writeFnBatch(batch); err != nil {
		b.onError(batch, err)
		return
	}
}

func (b *Batcher[T]) onError(batch []T, err error) {
	b.logger.Warn(
		"Batch insert failed, falling back to single inserts",
		"count", len(batch), "error", err,
	)
	for _, msg := range batch {
		if err := b.writeFnSingle(msg); err != nil {
			b.logger.Warn("Failed to store item", "error", err)
		}
	}
}
