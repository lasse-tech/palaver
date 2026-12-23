// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"sync"
	"time"
)

// membersEvery is the least time between two EventMembers a member can cause
// (status, activity, profile).
const membersEvery = 500 * time.Millisecond

// notice runs publish at most once per every: at once when idle, else once at
// the end of the interval.
type notice struct {
	every   time.Duration
	publish func()

	mu      sync.Mutex
	last    time.Time
	waiting bool
}

// raise asks for one publish; calls while one waits are merged into it.
func (n *notice) raise() {
	n.mu.Lock()
	if n.waiting {
		n.mu.Unlock()
		return
	}
	if wait := n.every - time.Since(n.last); wait > 0 {
		n.waiting = true
		n.mu.Unlock()
		time.AfterFunc(wait, n.fire)
		return
	}
	n.last = time.Now()
	n.mu.Unlock()
	n.publish()
}

// fire ends the wait; cleared before publishing, so later changes raise again.
func (n *notice) fire() {
	n.mu.Lock()
	n.waiting, n.last = false, time.Now()
	n.mu.Unlock()
	n.publish()
}
