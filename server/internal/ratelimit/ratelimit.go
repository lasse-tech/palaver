// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ratelimit keeps in-memory token buckets per key (IP address,
// username) and bounds concurrent expensive work.
package ratelimit

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"
)

// Limiter holds one token bucket per key. Each bucket holds up to Burst
// tokens and refills one token every Every.
type Limiter struct {
	burst float64
	every time.Duration
	now   func() time.Time

	mu        sync.Mutex
	buckets   map[string]*bucket
	lastSweep time.Time
}

type bucket struct {
	tokens float64
	at     time.Time
}

// New returns a limiter with buckets of burst tokens, refilled one per every.
func New(burst int, every time.Duration) *Limiter {
	return newWithClock(burst, every, time.Now)
}

func newWithClock(burst int, every time.Duration, now func() time.Time) *Limiter {
	return &Limiter{
		burst:     float64(burst),
		every:     every,
		now:       now,
		buckets:   map[string]*bucket{},
		lastSweep: now(),
	}
}

// refill brings key's bucket up to date; the caller holds mu.
func (l *Limiter) refill(key string, now time.Time) *bucket {
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: l.burst, at: now}
		l.buckets[key] = b
		return b
	}
	b.tokens = math.Min(l.burst, b.tokens+float64(now.Sub(b.at))/float64(l.every))
	b.at = now
	return b
}

// wait returns the time until b holds a whole token.
func (l *Limiter) wait(b *bucket) time.Duration {
	return time.Duration((1 - b.tokens) * float64(l.every))
}

// Take uses one token of key's bucket; if empty, false and the time until the next token.
func (l *Limiter) Take(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	b := l.refill(key, now)
	if b.tokens < 1 {
		return false, l.wait(b)
	}
	b.tokens--
	return true, 0
}

// Refund gives back a token taken from key's bucket, up to its burst.
func (l *Limiter) Refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.refill(key, l.now())
	b.tokens = math.Min(l.burst, b.tokens+1)
}

// Check reports whether key's bucket holds a token, without using it.
func (l *Limiter) Check(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[key]
	if b == nil {
		return true, 0
	}
	b = l.refill(key, now)
	if b.tokens < 1 {
		return false, l.wait(b)
	}
	return true, 0
}

// sweep periodically drops full buckets; the caller holds mu.
func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < time.Minute {
		return
	}
	l.lastSweep = now
	for k, b := range l.buckets {
		if b.tokens+float64(now.Sub(b.at))/float64(l.every) >= l.burst {
			delete(l.buckets, k)
		}
	}
}

// ErrBusy is returned by Gate.Enter when no slot became free in time.
var ErrBusy = errors.New("too much work at once")

// Gate lets at most n callers work at the same time.
type Gate struct {
	slots   chan struct{}
	timeout time.Duration
}

// NewGate returns a gate with n slots; Enter waits at most timeout.
func NewGate(n int, timeout time.Duration) *Gate {
	return &Gate{slots: make(chan struct{}, n), timeout: timeout}
}

// Enter takes a slot, waiting at most the gate's timeout; call the returned
// function when done. Errors: ErrBusy or the context's error.
func (g *Gate) Enter(ctx context.Context) (func(), error) {
	timer := time.NewTimer(g.timeout)
	defer timer.Stop()
	select {
	case g.slots <- struct{}{}:
		return func() { <-g.slots }, nil
	case <-timer.C:
		return nil, ErrBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
