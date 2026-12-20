// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"testing"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

func testSubscriber(p principal, queue int) *subscriber {
	return &subscriber{
		send:    make(chan outbound, queue),
		refresh: make(chan struct{}, 1),
		done:    make(chan struct{}),
		p:       p,
	}
}

func TestHubAudience(t *testing.T) {
	s := &Server{events: newHub()}
	member := testSubscriber(principal{user: store.User{ID: 1}, perms: perm.ViewChannel}, 4)
	pending := testSubscriber(principal{user: store.User{ID: 2, Pending: true}}, 4)
	s.events.add(member)
	s.events.add(pending)

	s.events.Publish(Event{Type: EventMessages, ChannelID: 7}, s.seeing(store.Channel{ID: 7}))
	s.events.Publish(Event{Type: EventMessages, ChannelID: 1}, s.seeing(store.Channel{ID: 1, Landing: true}))
	s.events.Publish(Event{Type: EventMe}, only(2))

	if got := len(member.send); got != 2 {
		t.Errorf("member got %d events, want 2 (both channels)", got)
	}
	if got := len(pending.send); got != 2 {
		t.Errorf("pending account got %d events, want 2 (landing channel, own account)", got)
	}
	if got := string((<-pending.send).msg); got != `{"type":"messages","channel_id":1}` {
		t.Errorf("pending account's first event = %s, want the landing channel", got)
	}
}

func TestHubDropsSlowSubscriber(t *testing.T) {
	h := newHub()
	sub := testSubscriber(principal{user: store.User{ID: 1}}, 1)
	h.add(sub)
	h.Publish(Event{Type: EventServer}, everyone)
	h.Publish(Event{Type: EventServer}, everyone)
	select {
	case <-sub.done:
	default:
		t.Fatal("a subscriber with a full queue must be stopped")
	}
}

func TestHubClosesOldestBeyondPerUser(t *testing.T) {
	h := newHub()
	var subs []*subscriber
	for range eventsPerUser + 1 {
		sub := testSubscriber(principal{user: store.User{ID: 1}}, 1)
		h.add(sub)
		subs = append(subs, sub)
	}
	h.add(testSubscriber(principal{user: store.User{ID: 2}}, 1))
	select {
	case <-subs[0].done:
	default:
		t.Fatal("the oldest connection must be closed")
	}
	if got := h.count(); got != eventsPerUser+1 {
		t.Errorf("%d connections, want %d", got, eventsPerUser+1)
	}
}

func TestPublishDefersAudienceDuringRefresh(t *testing.T) {
	h := newHub()
	sub := testSubscriber(principal{user: store.User{ID: 1}, perms: perm.ViewChannel}, 4)
	h.add(sub)
	h.Refresh(1)
	// The writer has taken the token and is still reloading.
	<-sub.refresh
	// The old principal would pass the audience; the check must wait for the reload.
	h.Publish(Event{Type: EventServer}, admins)
	out := <-sub.send
	if out.check == nil {
		t.Fatal("an event published during a pending refresh must carry its audience check")
	}
	if out.check(principal{perms: perm.ViewChannel}) {
		t.Error("the check must be judged against the reloaded principal")
	}
}
