// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"strings"
	"testing"
)

// PATCH /api/server and palaverd profile: name 1–64, subtitle 0–64, trimmed.
func TestServerNameAndSubtitle(t *testing.T) {
	long := strings.Repeat("ä", 65)
	cases := []struct {
		in             string
		name, subtitle bool
	}{
		{"Night Owls", true, true},
		{"", false, true},
		{"  ", false, true},
		{long, false, false},
		{long[2:], true, true},
	}
	for _, c := range cases {
		if _, got := ServerName(c.in); got != c.name {
			t.Errorf("ServerName(%q) ok = %v, want %v", c.in, got, c.name)
		}
		if _, got := ServerSubtitle(c.in); got != c.subtitle {
			t.Errorf("ServerSubtitle(%q) ok = %v, want %v", c.in, got, c.subtitle)
		}
	}
	if got, _ := ServerSubtitle("  KV  "); got != "KV" {
		t.Errorf("ServerSubtitle trims to %q", got)
	}
}
