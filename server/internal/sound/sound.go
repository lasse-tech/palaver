// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sound checks uploaded event sounds (docs/sounds.md): Ogg Opus,
// mono, short and small; stored as uploaded.
package sound

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
)

// Limits.
const (
	// MaxBytes is the largest accepted file.
	MaxBytes = 128 << 10
	// MaxMillis is the longest accepted sound.
	MaxMillis = 4000
	// tolerance: encoder rounding in the last page.
	tolerance = 50
)

// Events are the events that can have a sound.
var Events = []string{
	"voice-join", "voice-leave", "member-join", "member-leave",
	"mute", "unmute", "deafen", "undeafen", "ptt-on", "ptt-off",
	"share-start", "share-stop", "share-leave", "stream-start", "stream-stop", "message", "mention",
	"disconnected", "reconnected", "server-connected", "server-disconnected", "terminated",
	"call-ring", "call-dial",
}

// Known reports whether event can have a sound.
func Known(event string) bool {
	return slices.Contains(Events, event)
}

// Errors of Check.
var (
	ErrFormat   = errors.New("not an Ogg Opus file")
	ErrChannels = errors.New("not mono")
	ErrTooLong  = errors.New("longer than the maximum")
)

// Check validates an Ogg Opus file and returns its length in milliseconds.
func Check(data []byte) (int, error) {
	// First page: "OggS", 27-byte header, segment table, then
	// "OpusHead", version, channels, pre-skip.
	if len(data) < 28 || !bytes.Equal(data[:4], []byte("OggS")) {
		return 0, ErrFormat
	}
	head := 27 + int(data[26])
	if len(data) < head+19 || !bytes.Equal(data[head:head+8], []byte("OpusHead")) {
		return 0, ErrFormat
	}
	if data[head+9] != 1 {
		return 0, ErrChannels
	}
	preSkip := uint64(binary.LittleEndian.Uint16(data[head+10:]))
	// Last page granule position: 48 kHz samples incl. pre-skip.
	last := bytes.LastIndex(data, []byte("OggS"))
	if last < 0 || last+14 > len(data) {
		return 0, ErrFormat
	}
	granule := binary.LittleEndian.Uint64(data[last+6:])
	if granule <= preSkip {
		return 0, ErrFormat
	}
	samples := granule - preSkip
	if samples > (MaxMillis+tolerance)*48 {
		return 0, ErrTooLong
	}
	return int(samples) * 1000 / 48000, nil
}
