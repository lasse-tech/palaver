// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import "testing"

func TestDisplayName(t *testing.T) {
	for in, want := range map[string]string{
		" Mara ":                   "Mara",
		"Jo\u0308rg":               "J\u00f6rg",
		"Mara \u2764\ufe0f":        "Mara \u2764\ufe0f",
		"\U0001F989":               "\U0001F989",
		"Mara\u200b":               "",
		"Mara\u034f":               "",
		"Mara\u3164":               "",
		"Mara\ufe0f":               "",
		"\u2800":                   "",
		"a\u202eb":                 "",
		"L\u0430rs":                "", // Cyrillic a
		"\u13de\u13aa\u13a1\u13da": "", // Cherokee
		"Борис":                    "Борис",
		"Ελένη 7":                  "Ελένη 7",
		"Yuki ゆき 雪":                "Yuki ゆき 雪",
		"دانا Dana":                "دانا Dana",
		"Дана دانا":                "",
		"-= Mara =-":               "-= Mara =-",
	} {
		got, ok := displayName(in)
		if ok != (want != "") || (ok && got != want) {
			t.Errorf("displayName(%+q) = %+q, %v, want %+q", in, got, ok, want)
		}
	}
}

func TestSkeleton(t *testing.T) {
	for _, pair := range [][2]string{
		{"Lars", "\U0001D40B\U0001D41A\U0001D42B\U0001D42C"}, // mathematical bold
		{"Lars", "\uff2c\uff41\uff52\uff53"},                 // full width
		{"Lars", "Iars"},
		{"Oskar", "0skar"},
		{"Coca", "\u0421\u043e\u0441\u0430"}, // all Cyrillic
	} {
		if skeleton(pair[0]) != skeleton(pair[1]) {
			t.Errorf("%q and %q look alike: %q, %q", pair[0], pair[1], skeleton(pair[0]), skeleton(pair[1]))
		}
	}
	for _, pair := range [][2]string{{"Lars", "Lara"}, {"Jorg", "Jörg"}, {"Борис", "Boris"}} {
		if skeleton(pair[0]) == skeleton(pair[1]) {
			t.Errorf("%q and %q taken for the same", pair[0], pair[1])
		}
	}
}
