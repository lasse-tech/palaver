// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Characters of names and one-line texts others see.

const (
	// emojiStyle (U+FE0F) follows a symbol to show it as an emoji.
	emojiStyle = '\uFE0F'
	// brailleBlank is a symbol without ink.
	brailleBlank = '\u2800'
)

// displayName trims and composes (NFC) a display name; false unless it has 1
// to maxDisplayNameLen characters, none of them invisible ("Lars\u200b" or
// "Lars\u3164" would pass for "Lars"), and scripts that go together.
func displayName(name string) (string, bool) {
	name = strings.TrimSpace(norm.NFC.String(name))
	n := utf8.RuneCountInString(name)
	if n == 0 || n > maxDisplayNameLen {
		return name, false
	}
	var before rune
	for _, r := range name {
		if r == emojiStyle && unicode.Is(unicode.So, before) {
			before = r
			continue
		}
		if invisible(r) {
			return name, false
		}
		before = r
	}
	return name, scriptsFit(name)
}

// invisible: control and format characters and others drawn as nothing.
func invisible(r rune) bool {
	return r == brailleBlank || unicode.IsControl(r) ||
		unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// plainLine: no control characters and no bidi controls, which reorder the
// text around them. Joiners stay allowed (emoji).
func plainLine(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
	})
}
