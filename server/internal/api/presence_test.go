// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import "testing"

func TestPresenceInvisible(t *testing.T) {
	p := newPresence()
	p.set(1, "a", statusInvisible)
	p.set(2, "b", statusDND)

	if got := p.status(1, 2); got != statusOffline {
		t.Errorf("others see invisible user as %q, want offline", got)
	}
	if got := p.status(1, 1); got != statusInvisible {
		t.Errorf("invisible user sees themselves as %q, want invisible", got)
	}
	if got := p.status(2, 1); got != statusDND {
		t.Errorf("dnd user seen as %q", got)
	}
	if got := p.status(3, 1); got != statusOffline {
		t.Errorf("unknown user seen as %q, want offline", got)
	}
	p.set(2, "b", statusOffline)
	if got := p.status(2, 1); got != statusOffline {
		t.Errorf("signed-out user seen as %q, want offline", got)
	}
}

// Several devices: active beats idle; invisible and dnd beat both.
func TestPresenceSessions(t *testing.T) {
	p := newPresence()
	p.set(1, "desktop", statusOnline)
	if changed := p.set(1, "phone", statusIdle); changed {
		t.Error("an idle phone next to an active desktop changed the status")
	}
	if got := p.status(1, 2); got != statusOnline {
		t.Errorf("desktop online, phone idle: seen as %q, want online", got)
	}
	p.set(1, "phone", statusDND)
	if got := p.status(1, 2); got != statusDND {
		t.Errorf("do not disturb on one device: seen as %q, want dnd", got)
	}
	p.set(1, "phone", statusOffline)
	p.set(1, "desktop", statusIdle)
	if got := p.status(1, 2); got != statusIdle {
		t.Errorf("only an idle desktop left: seen as %q, want idle", got)
	}
}

// Activity shows while online; hidden from others when invisible.
func TestPresenceActivity(t *testing.T) {
	p := newPresence()
	p.set(1, "desktop", statusOnline)
	if !p.setActivity(1, "desktop", "Diablo IV") {
		t.Error("starting a game did not count as a change")
	}
	p.set(1, "phone", statusOnline)
	if p.setActivity(1, "phone", "") {
		t.Error("a phone without a game changed the activity")
	}
	if got := p.activity(1, 2); got != "Diablo IV" {
		t.Errorf("playing on the desktop: seen as %q", got)
	}
	p.set(1, "desktop", statusInvisible)
	if got := p.activity(1, 2); got != "" {
		t.Errorf("invisible: others see %q", got)
	}
	if got := p.activity(1, 1); got != "Diablo IV" {
		t.Errorf("invisible: the user sees %q", got)
	}
	p.set(1, "desktop", statusOffline)
	if got := p.activity(1, 1); got != "" {
		t.Errorf("desktop gone: activity %q", got)
	}
}
