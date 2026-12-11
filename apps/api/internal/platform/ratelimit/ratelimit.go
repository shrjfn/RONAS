// Package ratelimit is a small in-memory sliding-window limiter for the
// routes an attacker would hammer: sign-in, password reset, and gift-code
// guesses. It is keyed by account (an email or user id), not by IP, because
// behind Cloudflare and two nginx hops the client address is not reliable
// here; nginx adds a coarse per-address limit in front (deploy/nginx).
//
// State lives in one API process. Compose runs one API replica; a second
// replica would need a shared store.
package ratelimit

import (
	"crypto/sha256"
	"strings"
	"sync"
	"time"
)

// Limiter allows at most Max events per key in any Window.
type Limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu    sync.Mutex
	hits  map[[32]byte][]time.Time
	calls int
}

// New builds a limiter. now is the clock; nil means time.Now.
func New(max int, window time.Duration, now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{max: max, window: window, now: now, hits: map[[32]byte][]time.Time{}}
}

// Key normalizes an identifier (trimmed, lower case) and hashes it, so no
// email address is held in memory in the clear.
func key(id string) [32]byte {
	return sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(id))))
}

// Allow records one event for id and reports whether it is within the limit.
// A refused event is not recorded, so waiting out the window always works.
func (l *Limiter) Allow(id string) bool {
	if l == nil {
		return true
	}
	k := key(id)
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.calls%1024 == 0 {
		l.sweep(now)
	}
	recent := prune(l.hits[k], now.Add(-l.window))
	if len(recent) >= l.max {
		l.hits[k] = recent
		return false
	}
	l.hits[k] = append(recent, now)
	return true
}

// Reset forgets id, for example after a successful sign-in.
func (l *Limiter) Reset(id string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	delete(l.hits, key(id))
	l.mu.Unlock()
}

func (l *Limiter) sweep(now time.Time) {
	cutoff := now.Add(-l.window)
	for k, times := range l.hits {
		if recent := prune(times, cutoff); len(recent) == 0 {
			delete(l.hits, k)
		} else {
			l.hits[k] = recent
		}
	}
}

func prune(times []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(times) && !times[i].After(cutoff) {
		i++
	}
	return times[i:]
}
