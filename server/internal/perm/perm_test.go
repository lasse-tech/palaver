// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package perm

import "testing"

func TestHas(t *testing.T) {
	member := ViewChannel | SendMessages | Connect | Speak | ScreenShare
	if int64(member) != 124 {
		t.Fatalf("member bits = %d, seed migration assumes 124", member)
	}
	if !member.Has(Speak) || member.Has(ManageChannels) {
		t.Fatal("member permissions wrong")
	}
	if !Admin.Has(Moderate | ManageChannels) {
		t.Fatal("admin must imply everything")
	}
	if got := len(Admin.List()); got != len(Names) {
		t.Fatalf("admin lists %d permissions, want %d", got, len(Names))
	}
}

func TestInChannel(t *testing.T) {
	member := ViewChannel | SendMessages | Connect | Speak | ScreenShare
	if got := member.InChannel(0, SendMessages); got.Has(SendMessages) || !got.Has(ViewChannel) {
		t.Fatalf("deny send: %v", got.Flags())
	}
	if got := member.InChannel(SendMessages, SendMessages); !got.Has(SendMessages) {
		t.Fatal("an allow must beat a deny")
	}
	if got := member.InChannel(Admin|ManageChannels|Moderate, 0); got.Has(Admin) || got.Has(ManageChannels) || !got.Has(Moderate) {
		t.Fatalf("overrides may only touch channel flags: %v", got.Flags())
	}
	if got := Admin.InChannel(0, ChannelFlags); !got.Has(ViewChannel) {
		t.Fatal("admins keep everything")
	}
}

func TestParse(t *testing.T) {
	s, ok := Parse([]string{"speak", "moderate"})
	if !ok || s != Speak|Moderate {
		t.Fatalf("Parse = %d, %v", s, ok)
	}
	if _, ok := Parse([]string{"fly"}); ok {
		t.Fatal("unknown names must fail")
	}
	if got := (Admin | Speak).Flags(); len(got) != 2 {
		t.Fatalf("Flags = %v", got)
	}
}
