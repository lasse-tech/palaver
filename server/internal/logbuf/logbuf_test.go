// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package logbuf

import (
	"io"
	"log/slog"
	"testing"
)

func TestBufferKeepsNewest(t *testing.T) {
	buf := New(3)
	log := slog.New(NewHandler(buf, slog.NewTextHandler(io.Discard, nil)))
	log.Info("one")
	log.Warn("two", "user", 7)
	log.With("req", "a").WithGroup("g").Error("three", "err", "boom")
	log.Info("four")

	all := buf.Entries(slog.LevelInfo)
	if len(all) != 3 || all[0].Message != "four" || all[2].Message != "two" {
		t.Fatalf("entries = %+v, want four, three, two", all)
	}
	if all[0].Seq != 4 {
		t.Errorf("seq = %d, want 4", all[0].Seq)
	}
	warn := buf.Entries(slog.LevelWarn)
	if len(warn) != 2 || warn[0].Attrs["req"] != "a" || warn[0].Attrs["g.err"] != "boom" || warn[1].Attrs["user"] != "7" {
		t.Fatalf("warnings = %+v", warn)
	}
}
