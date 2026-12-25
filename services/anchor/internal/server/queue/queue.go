package queue

/*
 * Code adapted from centrifugal/centrifuge
 * https://github.com/centrifugal/centrifuge/tree/master/internal/queue
 *
 * MIT License
 * Copyright (c) 2023 Centrifugal Labs LTD
 */

import (
	"bytes"
	"errors"
	"sync"
	"time"
)

var ErrQueueClosed = errors.New("queue closed")

// Queue is an unbounded FIFO queue of byte payloads.
// The queue is goroutine safe.
// Inspired by http://blog.dubbelboer.com/2015/04/25/go-faster-queue.html (MIT).
type Queue struct {
	mu          sync.RWMutex
	cond        *sync.Cond
	nodes       [][]byte
	head        int
	tail        int
	cnt         int
	size        int
	closed      bool
	initCap     int
	shrinkTimer *time.Timer
}

// New returns a new queue with the given initial capacity.
func New(initialCapacity int) *Queue {
	if initialCapacity < 1 {
		initialCapacity = 1
	}

	sq := &Queue{
		initCap: initialCapacity,
		nodes:   make([][]byte, initialCapacity),
	}
	sq.cond = sync.NewCond(&sq.mu)
	return sq
}

// Write clones p and enqueues it, implementing io.Writer.
// Use Add directly when transferring ownership of an already-allocated or immutable slice.
func (q *Queue) Write(p []byte) (int, error) {
	if !q.Add(bytes.Clone(p)) {
		return 0, ErrQueueClosed
	}
	return len(p), nil
}

// Add appends a payload to the back of the queue.
// Returns false if the queue is closed, in which case the payload is dropped.
func (q *Queue) Add(data []byte) bool {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return false
	}
	if q.cnt == len(q.nodes) {
		// Also tested a growth rate of 1.5, see: http://stackoverflow.com/questions/2269063/buffer-growth-strategy
		// In Go this resulted in a higher memory usage.
		q.resize(max(q.cnt*2, q.initCap))
	}
	q.nodes[q.tail] = data
	q.tail = (q.tail + 1) % len(q.nodes)
	q.size += len(data)
	q.cnt++
	q.cond.Signal()
	q.mu.Unlock()
	return true
}

// AddMany appends multiple payloads to the back of the queue.
func (q *Queue) AddMany(items ...[]byte) bool {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return false
	}
	if len(items) == 0 {
		q.mu.Unlock()
		return true
	}

	// Calculate space needed and resize once if necessary.
	spaceNeeded := q.cnt + len(items)
	if spaceNeeded > len(q.nodes) {
		newCap := max(len(q.nodes), q.initCap)
		for newCap < spaceNeeded {
			newCap *= 2
		}
		q.resize(newCap)
	}

	// Now add all items without resize checks.
	for _, data := range items {
		q.nodes[q.tail] = data
		q.tail = (q.tail + 1) % len(q.nodes)
		q.size += len(data)
		q.cnt++
	}
	q.cond.Signal()
	q.mu.Unlock()
	return true
}

// CloseGraceful marks the queue as closed so no new items can be added,
// while allowing Wait and Remove* calls to drain any already-queued items.
func (q *Queue) CloseGraceful() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
	if q.shrinkTimer != nil {
		q.shrinkTimer.Stop()
	}
	q.cond.Broadcast()
}

// Close closes the queue and discards all entries.
// All goroutines blocked in Wait will return false.
func (q *Queue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
	q.cnt = 0
	q.head = 0
	q.tail = 0
	q.nodes = nil
	q.size = 0
	// Stop any pending delayed-shrink timer: its AfterFunc closure retains the
	// Queue, so leaving it armed keeps a closed connection's queue alive until it
	// fires. Stopping it lets the queue be collected now.
	if q.shrinkTimer != nil {
		q.shrinkTimer.Stop()
	}
	q.cond.Broadcast()
}

// CloseRemaining closes the queue and returns all remaining entries.
// All goroutines blocked in Wait will return false.
func (q *Queue) CloseRemaining() [][]byte {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return [][]byte{}
	}
	rem := make([][]byte, 0, q.cnt)
	for q.cnt > 0 {
		data := q.nodes[q.head]
		q.head = (q.head + 1) % len(q.nodes)
		q.cnt--
		rem = append(rem, data)
	}
	q.closed = true
	q.cnt = 0
	q.head = 0
	q.tail = 0
	q.nodes = nil
	q.size = 0
	// See Close: stop the delayed-shrink timer so the closed queue is collectable.
	if q.shrinkTimer != nil {
		q.shrinkTimer.Stop()
	}
	q.cond.Broadcast()
	return rem
}

// Closed returns true if the queue has been closed.
// The call cannot guarantee that the queue hasn't been closed while the
// function returns, so only "true" has a definite meaning.
func (q *Queue) Closed() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.closed
}

// Wait blocks until an item is available or the queue is closed and empty.
// Returns true if items are available, or false once the queue is closed and drained.
func (q *Queue) Wait() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for q.cnt == 0 && !q.closed {
		q.cond.Wait()
	}
	return q.cnt > 0
}

// Remove removes a single payload from the front of the queue.
// Returns false if the queue is empty or closed.
func (q *Queue) Remove() ([]byte, bool) {
	q.mu.Lock()
	if q.cnt == 0 {
		q.mu.Unlock()
		return nil, false
	}
	data := q.nodes[q.head]
	q.nodes[q.head] = nil // clear to avoid memory leak
	q.head = (q.head + 1) % len(q.nodes)
	q.cnt--
	q.size -= len(data)

	q.doShrinkLocked()

	q.mu.Unlock()
	return data, true
}

// RemoveMany removes up to maxItems payloads from the queue.
// If maxItems is -1, it removes all available payloads.
// Returns the slice of removed payloads and a boolean indicating whether
// at least one payload was removed.
func (q *Queue) RemoveMany(maxItems int) ([][]byte, bool) {
	q.mu.Lock()

	// Return false if there are no messages.
	if q.cnt == 0 {
		q.mu.Unlock()
		return nil, false
	}

	// Determine how many messages to remove.
	var count int
	if maxItems == -1 || q.cnt < maxItems {
		count = q.cnt
	} else {
		count = maxItems
	}

	messages := make([][]byte, 0, count)

	for range count {
		msg := q.nodes[q.head]
		q.nodes[q.head] = nil // clear to avoid memory leak
		q.head = (q.head + 1) % len(q.nodes)
		messages = append(messages, msg)
		q.cnt--
		q.size -= len(msg)
	}

	q.doShrinkLocked()

	q.mu.Unlock()
	return messages, true
}

// RemoveManyIntoShrink is RemoveManyInto plus the immediate shrink that
// RemoveMany performs, both in one critical section.
func (q *Queue) RemoveManyIntoShrink(buf [][]byte, maxItems int) (int, bool) {
	q.mu.Lock()

	if q.cnt == 0 {
		q.mu.Unlock()
		return 0, false
	}

	var count int
	if maxItems == -1 || q.cnt < maxItems {
		count = q.cnt
	} else {
		count = maxItems
	}
	if count > len(buf) {
		count = len(buf)
	}

	for i := range count {
		buf[i] = q.nodes[q.head]
		q.nodes[q.head] = nil
		q.head = (q.head + 1) % len(q.nodes)
		q.cnt--
		q.size -= len(buf[i])
	}

	q.doShrinkLocked()

	q.mu.Unlock()
	return count, true
}

// Cap returns the capacity of the underlying ring buffer.
func (q *Queue) Cap() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return cap(q.nodes)
}

// Len returns the current number of items in the queue.
func (q *Queue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.cnt
}

// Size returns the current total byte size of all queued items.
func (q *Queue) Size() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.size
}

// FinishCollect marks the end of batch collection and schedules delayed shrinking.
// If shrinkDelay is 0, shrinks immediately. Otherwise, schedules shrink after delay.
// Under load, the timer keeps resetting, keeping the queue at working set size.
func (q *Queue) FinishCollect(shrinkDelay time.Duration) {
	q.mu.Lock()

	if q.closed {
		// Close stopped the shrink timer so the queue can be collected; arming
		// (or Reset-ing) it here would retain the closed queue again.
		q.mu.Unlock()
		return
	}

	if shrinkDelay == 0 {
		// Immediate shrink
		q.doShrinkLocked()
		q.mu.Unlock()
		return
	}

	// Delayed shrink - reset timer if exists, create if not
	if q.shrinkTimer == nil {
		q.shrinkTimer = time.AfterFunc(shrinkDelay, func() {
			q.mu.Lock()
			if !q.closed {
				q.doShrinkLocked()
			}
			q.mu.Unlock()
		})
	} else {
		q.shrinkTimer.Reset(shrinkDelay)
	}
	q.mu.Unlock()
}

// RemoveManyInto removes up to maxItems payloads from the queue into the provided buffer.
// If maxItems is -1, it removes all available payloads.
// Returns the number of payloads actually removed and a boolean indicating whether
// at least one payload was removed.
// This method does not perform shrinking - that's deferred to FinishCollect.
func (q *Queue) RemoveManyInto(buf [][]byte, maxItems int) (int, bool) {
	q.mu.Lock()

	if q.cnt == 0 {
		q.mu.Unlock()
		return 0, false
	}

	var count int
	if maxItems == -1 || q.cnt < maxItems {
		count = q.cnt
	} else {
		count = maxItems
	}
	if count > len(buf) {
		count = len(buf)
	}

	for i := range count {
		buf[i] = q.nodes[q.head]
		q.nodes[q.head] = nil
		q.head = (q.head + 1) % len(q.nodes)
		q.cnt--
		q.size -= len(buf[i])
	}

	if q.cnt == 0 {
		q.head = 0
		q.tail = 0
	}

	q.mu.Unlock()
	return count, true
}

func (q *Queue) resize(n int) {
	nodes := make([][]byte, n)

	// Handle empty queue case.
	if q.cnt == 0 {
		q.head = 0
		q.tail = 0
		q.nodes = nodes
		return
	}

	// Normal case: copy the items from the old slice.
	if q.head < q.tail {
		copy(nodes, q.nodes[q.head:q.tail])
	} else {
		// Copy the segment from head to end.
		copied := copy(nodes, q.nodes[q.head:])
		// Copy the segment from beginning to tail.
		copy(nodes[copied:], q.nodes[:q.tail])
	}

	q.tail = q.cnt % n
	q.head = 0
	q.nodes = nodes
}

// doShrinkLocked performs the actual shrinking. Must be called with q.mu held.
func (q *Queue) doShrinkLocked() {
	if q.cnt == 0 {
		q.head = 0
		q.tail = 0
	}

	// Find n to resize to.
	n := -1
	k := len(q.nodes) / 2
	for {
		if k >= q.initCap && q.cnt <= k {
			n = k
		} else {
			break
		}
		k /= 2
	}
	if n != -1 {
		q.resize(n)
	}
}
