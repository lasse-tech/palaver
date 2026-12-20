// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import "testing"

func TestDoganEnvWebURL(t *testing.T) {
	cases := []struct {
		name, public, web string
		ok                bool
	}{
		{"unset", "https://palaver.social", "", true},
		{"same host", "https://palaver.social", "https://palaver.social/palaver/", true},
		{"other host", "https://palaver.social", "https://example.org/palaver/", false},
		{"without public", "", "https://palaver.social/palaver/", false},
		{"not a URL", "https://palaver.social", "palaver.social/palaver/", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("PALAVER_DOGAN_URL", "")
			t.Setenv("PALAVER_PUBLIC_URL", c.public)
			t.Setenv("PALAVER_WEB_URL", c.web)
			_, _, web, err := doganEnv()
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok = %v", err, c.ok)
			}
			if c.ok && web != c.web {
				t.Fatalf("web = %q, want %q", web, c.web)
			}
		})
	}
}
