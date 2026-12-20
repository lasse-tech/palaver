// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Usernames derived from display names (#126).

// umlauts transliterates German umlauts ("Jürgen" → "juergen").
var umlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "Ä", "Ae", "Ö", "Oe", "Ü", "Ue", "ß", "ss", "ẞ", "Ss")

// usernameFallback is the base for display names with nothing to keep.
const usernameFallback = "user"

// usernameBase turns a display name into a username matching usernamePattern
// apart from length: lower case, letters and digits, no accents, "-" and "_"
// between words, other separators as one ".". Too short: usernameFallback.
func usernameBase(displayName string) string {
	plain, _, err := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC),
		umlauts.Replace(displayName))
	if err != nil {
		plain = displayName
	}
	var b strings.Builder
	var sep rune // pending separator
	for _, r := range strings.ToLower(plain) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			if sep != 0 && b.Len() > 0 {
				b.WriteRune(sep)
			}
			sep = 0
			b.WriteRune(r)
		case r == '-' || r == '_':
			sep = r
		case sep == 0:
			sep = '.'
		}
	}
	if b.Len() < minUsernameLen-1 {
		return usernameFallback
	}
	return b.String()
}

// usernameCandidates are the first n names to try: the base, then with 2, 3, …
// appended (from 1 while the base is too short), each cut to maxUsernameLen.
func usernameCandidates(base string, n int) []string {
	out := make([]string, 0, n)
	for i := 1; len(out) < n; i++ {
		suffix := ""
		if i > 1 || len(base) < minUsernameLen {
			suffix = strconv.Itoa(i)
		}
		stem := base
		if len(stem)+len(suffix) > maxUsernameLen {
			stem = strings.TrimRight(stem[:maxUsernameLen-len(suffix)], "._-")
		}
		out = append(out, stem+suffix)
	}
	return out
}
