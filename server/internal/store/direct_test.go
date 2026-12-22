// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"testing"

	"github.com/lasse-tech/palaver/server/internal/perm"
)

func TestDirectPerms(t *testing.T) {
	call := perm.Connect | perm.Speak | perm.Camera | perm.ScreenShare
	write := perm.SendMessages | perm.AttachFiles
	for _, tc := range []struct {
		name             string
		base             perm.Set
		peerActive, pair bool
		want             perm.Set
	}{
		{"admin", perm.Admin, true, true, perm.ViewChannel | write | call},
		{"member", write | perm.Connect | perm.Speak, true, true, perm.ViewChannel | write | perm.Connect | perm.Speak},
		{"own", perm.Admin, true, false, perm.ViewChannel | write},
		{"inactive peer", perm.Admin, false, true, perm.ViewChannel},
	} {
		if got := directPerms(tc.base, tc.peerActive, tc.pair); got != tc.want {
			t.Errorf("%s: directPerms = %b, want %b", tc.name, got, tc.want)
		}
	}
}
