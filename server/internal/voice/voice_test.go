// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"slices"
	"testing"

	"github.com/lasse-tech/palaver/server/internal/perm"
)

func TestGrant(t *testing.T) {
	listener := Grant("channel-1", Rights{Perms: perm.ViewChannel | perm.Connect, Hear: true})
	if listener.GetCanPublish() || len(listener.CanPublishSources) != 0 {
		t.Fatal("listener must not publish")
	}
	if !listener.GetCanSubscribe() || !listener.RoomJoin || listener.Room != "channel-1" {
		t.Fatal("listener must join and subscribe")
	}

	speaker := Grant("channel-1", Rights{Perms: perm.Connect | perm.Speak, Hear: true})
	if !slices.Equal(speaker.CanPublishSources, []string{"microphone"}) {
		t.Fatalf("speaker sources = %v", speaker.CanPublishSources)
	}

	// Share sound is audio: never without Speak (server mute, speak=false guest).
	sharer := Grant("channel-1", Rights{Perms: perm.Connect | perm.ScreenShare, Hear: true})
	if !slices.Equal(sharer.CanPublishSources, []string{"screen_share"}) {
		t.Fatalf("sharer without speak sources = %v", sharer.CanPublishSources)
	}

	viewer := Grant("channel-1", Rights{Perms: perm.Connect | perm.Camera, Hear: true})
	if !slices.Equal(viewer.CanPublishSources, []string{"camera"}) {
		t.Fatalf("camera without speak sources = %v", viewer.CanPublishSources)
	}

	admin := Grant("channel-1", Rights{Perms: perm.Admin, Hear: true})
	if !slices.Contains(admin.CanPublishSources, "screen_share") || !slices.Contains(admin.CanPublishSources, "camera") {
		t.Fatalf("admin sources = %v", admin.CanPublishSources)
	}

	// AFK channel: no publish, no subscribe.
	afk := Grant("channel-1", Rights{})
	if afk.GetCanPublish() || afk.GetCanSubscribe() || !afk.RoomJoin {
		t.Fatal("AFK participant must join without publishing or hearing")
	}
}

func TestRoomPrefix(t *testing.T) {
	cfg := Config{URL: "wss://example.org/livekit", APIKey: "key", APISecret: "secret"}
	plain, err := NewIssuer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RoomPrefix = "gilde-"
	prefixed, err := NewIssuer(cfg)
	if err != nil {
		t.Fatal(err)
	}

	// No prefix: plain room names.
	if got := plain.roomName(3); got != "channel-3" {
		t.Fatalf("plain room = %q", got)
	}
	if got := prefixed.roomName(3); got != "gilde-channel-3" {
		t.Fatalf("prefixed room = %q", got)
	}

	// Each prefix matches only its own rooms.
	for _, c := range []struct {
		issuer *Issuer
		room   string
		want   bool
	}{
		{plain, "channel-3", true},
		{plain, "gilde-channel-3", false},
		{prefixed, "gilde-channel-3", true},
		{prefixed, "channel-3", false},
		{prefixed, "gilde-channel-x", false},
	} {
		id, ok := c.issuer.channelOf(c.room)
		if ok != c.want || (ok && id != 3) {
			t.Errorf("channelOf(%q) with prefix %q = %d, %v", c.room, c.issuer.cfg.RoomPrefix, id, ok)
		}
	}

	cfg.RoomPrefix = "Gilde/"
	if _, err := NewIssuer(cfg); err == nil {
		t.Fatal("prefix with upper case and / must be refused")
	}
}

// Guest identities never parse as a user ID (#170).
func TestIdentity(t *testing.T) {
	for _, who := range []Who{Member(7), Guest(7)} {
		got, ok := parseIdentity(who.Identity())
		if !ok || got != who {
			t.Fatalf("parseIdentity(%q) = %v, %v", who.Identity(), got, ok)
		}
	}
	if Guest(7).Identity() == Member(7).Identity() {
		t.Fatal("guest and member share an identity")
	}
	for _, bad := range []string{"", "guest-", "guest-x", "guest--1", "0", "-3", "x"} {
		if _, ok := parseIdentity(bad); ok {
			t.Fatalf("parseIdentity(%q) accepted", bad)
		}
	}
}
