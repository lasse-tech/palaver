// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"testing"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

func TestChangedFlags(t *testing.T) {
	old := []store.Override{
		{RoleID: 1, Allow: perm.ViewChannel, Deny: perm.Speak},
		{RoleID: 2, Deny: perm.Moderate},
	}
	next := []store.Override{
		{RoleID: 1, Allow: perm.ViewChannel | perm.SendMessages, Deny: perm.Speak},
		{RoleID: 3, Allow: perm.Connect},
	}
	// Role 1 gains send_messages, role 2 loses its moderate deny, role 3
	// gets connect; view_channel and speak stay as they were.
	want := perm.SendMessages | perm.Moderate | perm.Connect
	if got := changedFlags(old, next); got != want {
		t.Errorf("changedFlags = %v, want %v", got.Flags(), want.Flags())
	}
	if got := changedFlags(old, old); got != 0 {
		t.Errorf("unchanged overrides: %v", got.Flags())
	}
}
