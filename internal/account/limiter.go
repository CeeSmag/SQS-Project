package account

import (
	"sync"
	"time"
)

const (
	// maxFailedLogins failed sign-ins within lockoutWindow lock an email
	// until the window that began with the first failure ends.
	maxFailedLogins = 5
	lockoutWindow   = 15 * time.Minute
	// pruneThreshold bounds the failure map: past it, stale entries are
	// dropped on the next failure.
	pruneThreshold = 10_000
)

type failureRecord struct {
	count int
	first time.Time
}

// limiter slows password guessing by counting failed sign-ins per email.
// It lives in process memory, which is enough for the single replica the
// tracker runs as; each extra replica would keep its own count.
type limiter struct {
	mu       sync.Mutex
	failures map[string]failureRecord
}

func newLimiter() *limiter {
	return &limiter{failures: make(map[string]failureRecord)}
}

// isLocked reports whether key has reached maxFailedLogins inside the
// current window.
func (l *limiter) isLocked(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	rec, ok := l.failures[key]
	return ok && rec.count >= maxFailedLogins && now.Before(rec.first.Add(lockoutWindow))
}

// fail records one failed sign-in for key.
func (l *limiter) fail(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.failures) >= pruneThreshold {
		for k, rec := range l.failures {
			if !now.Before(rec.first.Add(lockoutWindow)) {
				delete(l.failures, k)
			}
		}
	}

	rec, ok := l.failures[key]
	if !ok || !now.Before(rec.first.Add(lockoutWindow)) {
		rec = failureRecord{first: now}
	}
	rec.count++
	l.failures[key] = rec
}

// reset forgets key's failures after a successful sign-in.
func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.failures, key)
}
