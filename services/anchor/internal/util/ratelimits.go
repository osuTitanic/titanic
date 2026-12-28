package util

import (
	"math"
	"sync"
	"time"
)

// RateLimiter is a simple rate limiter that allows
// a certain number of requests per period.
type RateLimiter struct {
	mu sync.Mutex

	limit         int
	period        time.Duration
	cooldown      time.Duration
	ratePerSecond float64

	allowance   float64
	lastCheck   time.Time
	cooldownEnd time.Time
}

func NewRateLimiter(limit int, period time.Duration, cooldown time.Duration) *RateLimiter {
	ratePerSecond := math.Inf(1)
	if period > 0 {
		ratePerSecond = float64(limit) / period.Seconds()
	}

	return &RateLimiter{
		limit:         limit,
		period:        period,
		cooldown:      cooldown,
		ratePerSecond: ratePerSecond,
		allowance:     float64(limit),
		lastCheck:     time.Now(),
	}
}

// RatePerSecond returns the number of allowed requests per second.
func (limiter *RateLimiter) RatePerSecond() float64 {
	return limiter.ratePerSecond
}

// IsOnCooldown reports whether the rate limiter is currently in its cooldown period.
func (limiter *RateLimiter) IsOnCooldown() bool {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()

	if limiter.cooldownEnd.IsZero() {
		return false
	}

	if !time.Now().Before(limiter.cooldownEnd) {
		limiter.cooldownEnd = time.Time{} // <- "zero" time
		return false
	}

	return true
}

// Allow reports whether a request is allowed.
// If the limit has been exceeded, the limiter enters cooldown and returns false.
func (limiter *RateLimiter) Allow() bool {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()

	currentTime := time.Now()

	if !limiter.cooldownEnd.IsZero() {
		if currentTime.Before(limiter.cooldownEnd) {
			return false
		}
		limiter.cooldownEnd = time.Time{} // <- "zero" time
	}

	elapsed := currentTime.Sub(limiter.lastCheck)

	// Refill allowance based on elapsed time
	if math.IsInf(limiter.ratePerSecond, 1) {
		limiter.allowance = float64(limiter.limit)
	} else if elapsed > 0 {
		limiter.allowance = min(
			float64(limiter.limit),
			limiter.allowance+elapsed.Seconds()*limiter.ratePerSecond,
		)
	}
	limiter.lastCheck = currentTime

	if limiter.allowance < 1.0 {
		if limiter.cooldown > 0 {
			limiter.cooldownEnd = currentTime.Add(limiter.cooldown)
		}
		return false
	}

	limiter.allowance -= 1.0
	return true
}
