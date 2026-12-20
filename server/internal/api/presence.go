// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"sync"
	"time"

	"github.com/lasse-tech/palaver/server/internal/auth"
)

// Presence statuses; offline after presenceTimeout without a report. Invisible shows as offline to others.
const (
	statusOnline    = "online"
	statusIdle      = "idle"
	statusDND       = "dnd"
	statusInvisible = "invisible"
	statusOffline   = "offline"

	presenceTimeout = 75 * time.Second
)

// presence holds the last reported status per session, in memory only; a
// user's status combines their sessions (statusRank).
type presence struct {
	mu   sync.Mutex
	seen map[int64]map[string]presenceEntry
}

type presenceEntry struct {
	status string
	at     time.Time
	// idleSince: last input on the device (desktop app); zero: unknown.
	idleSince time.Time
	// activity: game being played (desktop app); empty: none.
	activity string
}

// statusRank orders session statuses: invisible, dnd, online, idle.
var statusRank = map[string]int{statusInvisible: 4, statusDND: 3, statusOnline: 2, statusIdle: 1}

func newPresence() *presence {
	return &presence{seen: map[int64]map[string]presenceEntry{}}
}

// combined is a user's status from their live sessions; p.mu is held.
func (p *presence) combined(userID int64) string {
	best := statusOffline
	for _, e := range p.seen[userID] {
		if time.Since(e.at) <= presenceTimeout && statusRank[e.status] > statusRank[best] {
			best = e.status
		}
	}
	return best
}

// set records a session's report ("offline" drops the session) and reports
// whether the user's status changed.
func (p *presence) set(userID int64, session, status string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	was := p.combined(userID)
	if status == statusOffline {
		delete(p.seen[userID], session)
		if len(p.seen[userID]) == 0 {
			delete(p.seen, userID)
		}
	} else {
		if p.seen[userID] == nil {
			p.seen[userID] = map[string]presenceEntry{}
		}
		e := p.seen[userID][session]
		e.status, e.at = status, time.Now()
		p.seen[userID][session] = e
	}
	return was != p.combined(userID)
}

// combinedActivity is the lowest-sorting game across live sessions; p.mu is held.
func (p *presence) combinedActivity(userID int64) string {
	best := ""
	for _, e := range p.seen[userID] {
		if e.activity != "" && time.Since(e.at) <= presenceTimeout && (best == "" || e.activity < best) {
			best = e.activity
		}
	}
	return best
}

// setActivity records a session's game ("" for none) and reports whether the
// user's activity changed. Unknown sessions are ignored.
func (p *presence) setActivity(userID int64, session, activity string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.seen[userID][session]
	if !ok || e.activity == activity {
		return false
	}
	was := p.combinedActivity(userID)
	e.activity = activity
	p.seen[userID][session] = e
	return was != p.combinedActivity(userID)
}

// expire drops sessions older than presenceTimeout and reports whether any
// status or activity changed.
func (p *presence) expire() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := false
	for id, sessions := range p.seen {
		was := statusOffline
		wasActivity := ""
		for _, e := range sessions {
			if statusRank[e.status] > statusRank[was] {
				was = e.status
			}
			if e.activity != "" && (wasActivity == "" || e.activity < wasActivity) {
				wasActivity = e.activity
			}
		}
		for key, e := range sessions {
			if time.Since(e.at) > presenceTimeout {
				delete(sessions, key)
			}
		}
		if len(sessions) == 0 {
			delete(p.seen, id)
		}
		if p.combined(id) != was || p.combinedActivity(id) != wasActivity {
			changed = true
		}
	}
	return changed
}

// reportIdle records a session's idle time in seconds; negative clears it.
func (p *presence) reportIdle(userID int64, session string, seconds int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.seen[userID][session]
	if !ok {
		return
	}
	if seconds < 0 {
		e.idleSince = time.Time{}
	} else {
		e.idleSince = time.Now().Add(-time.Duration(seconds) * time.Second)
	}
	p.seen[userID][session] = e
}

// touch resets idleSince on every device that reports idle time.
func (p *presence) touch(userID int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for key, e := range p.seen[userID] {
		if !e.idleSince.IsZero() {
			e.idleSince = now
			p.seen[userID][key] = e
		}
	}
}

// idleFor is the shortest idle time across live devices that report one;
// false if none does.
func (p *presence) idleFor(userID int64) (time.Duration, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var least time.Duration
	found := false
	for _, e := range p.seen[userID] {
		if e.idleSince.IsZero() || time.Since(e.at) > presenceTimeout {
			continue
		}
		if d := time.Since(e.idleSince); !found || d < least {
			least, found = d, true
		}
	}
	return least, found
}

// forget drops every session of a user.
func (p *presence) forget(userID int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.seen, userID)
}

// status is a user's status as seen by viewer; invisible only for themselves.
func (p *presence) status(userID, viewer int64) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.combined(userID)
	if st == statusInvisible && userID != viewer {
		return statusOffline
	}
	return st
}

// activity is a user's game as seen by viewer; empty when offline or
// invisible to the viewer.
func (p *presence) activity(userID, viewer int64) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.combined(userID)
	if st == statusOffline || (st == statusInvisible && userID != viewer) {
		return ""
	}
	return p.combinedActivity(userID)
}

// invisible reports whether a user is invisible.
func (p *presence) invisible(userID int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.combined(userID) == statusInvisible
}

// sessionKey is the presence key of a session: the token hash.
func sessionKey(token string) string {
	return string(auth.HashToken(token))
}
