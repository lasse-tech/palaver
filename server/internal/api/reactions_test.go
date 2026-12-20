// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import "testing"

func TestValidEmoji(t *testing.T) {
	for _, e := range []string{"👍", "❤️", "🇩🇪", "👍🏽", "👨‍👩‍👧"} {
		if !validEmoji(e) {
			t.Errorf("validEmoji(%q) = false, want true", e)
		}
	}
	for _, e := range []string{"", "a", "👍 ", "lol", "\n", string(make([]byte, maxEmojiBytes+1))} {
		if validEmoji(e) {
			t.Errorf("validEmoji(%q) = true, want false", e)
		}
	}
}
