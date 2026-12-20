// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"slices"
	"testing"
)

func TestUsernameBase(t *testing.T) {
	for in, want := range map[string]string{
		"Jürgen Weiß":    "juergen.weiss",
		"José":           "jose",
		"Dark_Knight 42": "dark_knight.42",
		"  Mara  ":       "mara",
		"Anne-Marie":     "anne-marie",
		"🦉🦉":             usernameFallback,
		"X":              usernameFallback,
		"Al":             "al",
		"Ｗｉｄｅ":           usernameFallback,
		"a.b..c":         "a.b.c",
	} {
		if got := usernameBase(in); got != want {
			t.Errorf("usernameBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUsernameCandidates(t *testing.T) {
	if got := usernameCandidates("mara", 3); !slices.Equal(got, []string{"mara", "mara2", "mara3"}) {
		t.Errorf("mara: %v", got)
	}
	if got := usernameCandidates("al", 2); !slices.Equal(got, []string{"al1", "al2"}) {
		t.Errorf("al: %v", got)
	}
	long := "abcdefghijklmnopqrstuvwxyzabcdef" // 32
	for _, c := range usernameCandidates(long, usernameTries) {
		if !usernamePattern.MatchString(c) {
			t.Errorf("%q breaks the rules", c)
		}
	}
}
