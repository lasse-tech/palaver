// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package ratelimit

import (
	"context"
	"errors"
	"testing"
	"time"
)

// len is the number of buckets held.
func (l *Limiter) len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestTake(t *testing.T) {
	c := &clock{t: time.Unix(1_000_000, 0)}
	l := newWithClock(3, 10*time.Second, c.now)
	for i := range 3 {
		if ok, _ := l.Take("a"); !ok {
			t.Fatalf("take %d refused within the burst", i+1)
		}
	}
	ok, wait := l.Take("a")
	if ok || wait != 10*time.Second {
		t.Fatalf("4th take = %v, %v; want refused, 10s", ok, wait)
	}
	if ok, _ := l.Take("b"); !ok {
		t.Fatal("other keys have their own bucket")
	}
	c.t = c.t.Add(4 * time.Second)
	if ok, wait := l.Take("a"); ok || wait != 6*time.Second {
		t.Fatalf("after 4s = %v, %v; want refused, 6s", ok, wait)
	}
	c.t = c.t.Add(6 * time.Second)
	if ok, _ := l.Take("a"); !ok {
		t.Fatal("one token refilled after 10s")
	}
	c.t = c.t.Add(time.Hour)
	for i := range 3 {
		if ok, _ := l.Take("a"); !ok {
			t.Fatalf("refill stops at the burst, take %d refused", i+1)
		}
	}
	if ok, _ := l.Take("a"); ok {
		t.Fatal("refill must not exceed the burst")
	}
}

func TestCheckUsesNothing(t *testing.T) {
	c := &clock{t: time.Unix(1_000_000, 0)}
	l := newWithClock(1, time.Minute, c.now)
	for range 5 {
		if ok, _ := l.Check("u"); !ok {
			t.Fatal("check of an unused key refused")
		}
	}
	if l.len() != 0 {
		t.Fatal("check must not create buckets")
	}
	l.Take("u")
	if ok, wait := l.Check("u"); ok || wait != time.Minute {
		t.Fatalf("check after the last token = %v, %v; want refused, 1m", ok, wait)
	}
}

func TestSweep(t *testing.T) {
	c := &clock{t: time.Unix(1_000_000, 0)}
	l := newWithClock(2, time.Second, c.now)
	l.Take("old")
	c.t = c.t.Add(2 * time.Minute)
	l.Take("new")
	if l.len() != 1 {
		t.Fatalf("buckets after sweep = %d, want 1 (the refilled one dropped)", l.len())
	}
}

func TestGate(t *testing.T) {
	g := NewGate(2, 20*time.Millisecond)
	ctx := context.Background()
	leave1, err := g.Enter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	leave2, err := g.Enter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Enter(ctx); !errors.Is(err, ErrBusy) {
		t.Fatalf("third enter = %v, want ErrBusy", err)
	}
	leave1()
	leave3, err := g.Enter(ctx)
	if err != nil {
		t.Fatalf("enter after leave = %v", err)
	}
	leave2()
	leave3()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	g = NewGate(0, time.Second)
	if _, err := g.Enter(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("enter with cancelled context = %v", err)
	}
}
