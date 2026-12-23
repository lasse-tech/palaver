// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// Names that look like someone else's, after Unicode TR 39 and TR 31.

// eastAsian scripts are written together.
var eastAsian = []*unicode.RangeTable{
	unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo, unicode.Hangul,
}

// twins have letters drawn like Latin ones, so they do not mix with Latin.
var twins = []*unicode.RangeTable{unicode.Cyrillic, unicode.Greek, unicode.Armenian}

// otherScripts are the remaining scripts in everyday use (TR 31, table 5).
// Those left out, e.g. Cherokee and Lisu, are full of letters drawn like
// Latin ones.
var otherScripts = []*unicode.RangeTable{
	unicode.Arabic, unicode.Bengali, unicode.Devanagari, unicode.Ethiopic, unicode.Georgian,
	unicode.Gujarati, unicode.Gurmukhi, unicode.Hebrew, unicode.Kannada, unicode.Khmer, unicode.Lao,
	unicode.Malayalam, unicode.Myanmar, unicode.Oriya, unicode.Sinhala, unicode.Tamil, unicode.Telugu,
	unicode.Thaana, unicode.Thai, unicode.Tibetan,
}

// scriptsFit: the letters come from one script, or from Latin and one more
// that is not among twins. Digits, punctuation and symbols go with any.
func scriptsFit(name string) bool {
	var latin, twin bool
	var other *unicode.RangeTable
	for _, r := range name {
		if !unicode.IsLetter(r) || unicode.Is(unicode.Common, r) {
			continue
		}
		if unicode.Is(unicode.Latin, r) {
			latin = true
			continue
		}
		script, isTwin := scriptOf(r)
		if script == nil || (other != nil && other != script) {
			return false
		}
		other, twin = script, isTwin
	}
	return !latin || !twin
}

// scriptOf returns the script of a non-Latin letter (unicode.Han for all of
// eastAsian) and whether it is one of twins; nil: not in everyday use.
func scriptOf(r rune) (*unicode.RangeTable, bool) {
	if unicode.In(r, eastAsian...) {
		return unicode.Han, false
	}
	for _, t := range twins {
		if unicode.Is(t, r) {
			return t, true
		}
	}
	for _, t := range otherScripts {
		if unicode.Is(t, r) {
			return t, false
		}
	}
	return nil, false
}

// lookalikes pairs characters with the ones they are drawn like.
var lookalikes = strings.NewReplacer(
	// Latin and digits
	"I", "l", "1", "l", "|", "l", "0", "o", "ı", "i", "ɑ", "a", "ɡ", "g",
	// Cyrillic
	"А", "a", "В", "b", "С", "c", "Е", "e", "Н", "h", "І", "l", "Ӏ", "l", "Ј", "j", "К", "k", "М", "m",
	"О", "o", "Р", "p", "Ѕ", "s", "Т", "t", "Х", "x", "У", "y", "Ү", "y", "Ԛ", "q", "Ԝ", "w", "Ԁ", "d",
	"а", "a", "с", "c", "е", "e", "һ", "h", "і", "i", "ӏ", "l", "ј", "j", "к", "k", "о", "o", "р", "p",
	"ѕ", "s", "х", "x", "у", "y", "ү", "y", "ԛ", "q", "ԝ", "w", "ԁ", "d", "ѵ", "v",
	"Ё", "ë", "ё", "ë", "Ї", "ï", "ї", "ï",
	// Greek
	"Α", "a", "Β", "b", "Ε", "e", "Ζ", "z", "Η", "h", "Ι", "l", "Κ", "k", "Μ", "m", "Ν", "n", "Ο", "o",
	"Ρ", "p", "Τ", "t", "Υ", "y", "Χ", "x",
	"α", "a", "ι", "i", "κ", "k", "ν", "v", "ο", "o", "ρ", "p", "υ", "u", "ϲ", "c", "ϳ", "j",
	// Armenian
	"Տ", "s", "Օ", "o", "Լ", "l", "Ս", "u", "օ", "o", "ո", "n", "ս", "u", "հ", "h", "ց", "g", "զ", "q",
)

// skeleton is the same for names that look the same: mathematical, full-width
// and other styled letters become plain ones (NFKC), lookalikes one letter.
func skeleton(name string) string {
	return strings.ToLower(lookalikes.Replace(norm.NFKC.String(name)))
}

// nameFree returns store.ErrDisplayNameTaken if name looks like that of
// another account or guest; except is the caller's own account (0: none).
// Equal names are up to the store.
func (s *Server) nameFree(ctx context.Context, name string, except int64) error {
	names, err := s.store.DisplayNames(ctx, except)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(names, looksLike(name)) {
		return store.ErrDisplayNameTaken
	}
	return nil
}

// looksLike reports for a name whether it looks like name.
func looksLike(name string) func(string) bool {
	want := skeleton(name)
	return func(other string) bool { return skeleton(other) == want }
}
