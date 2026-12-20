// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"testing"
	"time"
)

// A used session lives SessionLifetime from its last use; written at most once per renewal period.
func TestSessionRenewal(t *testing.T) {
	now := time.Date(2026, 11, 7, 18, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		expires time.Time
		due     bool
	}{
		{"fresh login", now.Add(SessionLifetime), false},
		{"renewed an hour ago", now.Add(SessionLifetime - time.Hour), false},
		{"renewed a day ago", now.Add(SessionLifetime - sessionRenewal), true},
		{"last day", now.Add(time.Hour), true},
	}
	for _, c := range cases {
		renewed, due := renewal(now, c.expires)
		if due != c.due {
			t.Errorf("%s: due = %v, want %v", c.name, due, c.due)
		}
		if !renewed.Equal(now.Add(SessionLifetime)) {
			t.Errorf("%s: renewed to %v", c.name, renewed)
		}
	}
}
