package util

import (
	"sync"
	"time"
)

type count struct {
	second int64
	count  int
}

// Counter counts records made over a sliding time window.
type Counter struct {
	mu sync.Mutex

	window  time.Duration
	records []count
}

func NewCounter(window time.Duration) *Counter {
	return &Counter{window: window}
}

// Rate returns the number of records recorded within the current window.
func (counter *Counter) Rate() int {
	counter.mu.Lock()
	defer counter.mu.Unlock()

	counter.cleanup(time.Now())

	total := 0
	for _, entry := range counter.records {
		total += entry.count
	}
	return total
}

// Record records a... record (duh) at the current time.
func (counter *Counter) Record() {
	counter.mu.Lock()
	defer counter.mu.Unlock()

	now := time.Now()
	second := now.Unix()

	if n := len(counter.records); n > 0 && counter.records[n-1].second == second {
		counter.records[n-1].count++
		return
	}

	counter.records = append(counter.records, count{
		second: second,
		count:  1,
	})
	counter.cleanup(now)
}

func (counter *Counter) cleanup(now time.Time) {
	cutoff := now.Add(-counter.window).Unix()

	expired := 0
	for expired < len(counter.records) && counter.records[expired].second <= cutoff {
		expired++
	}
	if expired == 0 {
		return
	}

	n := copy(counter.records, counter.records[expired:])
	counter.records = counter.records[:n]
}
