// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package sound

import (
	"errors"
	"os"
	"testing"
)

func TestCheck(t *testing.T) {
	cases := []struct {
		file   string
		millis int
		want   error
	}{
		{"testdata/mono-1s.opus", 1000, nil},
		{"testdata/mono-5s.opus", 0, ErrTooLong},
		{"testdata/stereo-1s.opus", 0, ErrChannels},
	}
	for _, c := range cases {
		data, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		millis, err := Check(data)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.file, err, c.want)
		}
		if c.millis != 0 && (millis < c.millis-30 || millis > c.millis+30) {
			t.Errorf("%s: %d ms, want about %d", c.file, millis, c.millis)
		}
	}
	if _, err := Check([]byte("RIFF....WAVEfmt ")); !errors.Is(err, ErrFormat) {
		t.Errorf("WAV: err = %v, want ErrFormat", err)
	}
}
