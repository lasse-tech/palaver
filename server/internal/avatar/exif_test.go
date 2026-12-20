// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package avatar

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// withOrientation inserts an EXIF APP1 orientation segment after the SOI marker.
func withOrientation(t *testing.T, jpg []byte, o uint16, order binary.ByteOrder) []byte {
	t.Helper()
	var tiff bytes.Buffer
	if order == binary.LittleEndian {
		tiff.WriteString("II")
	} else {
		tiff.WriteString("MM")
	}
	for _, v := range []any{uint16(42), uint32(8), uint16(1), // header, IFD0 with one entry
		uint16(tagOrientation), uint16(typeShort), uint32(1), o, uint16(0), // the entry
		uint32(0)} { // no next IFD
		if err := binary.Write(&tiff, order, v); err != nil {
			t.Fatal(err)
		}
	}
	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	// length bytes, "Exif\0\0", TIFF header, one IFD entry, next-IFD offset
	const segLen = 2 + 6 + 8 + 2 + 12 + 4
	if len(payload)+2 != segLen {
		t.Fatalf("APP1 payload is %d bytes, want %d", len(payload), segLen-2)
	}
	seg := []byte{0xFF, markerAPP1, 0, segLen}
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	out = append(out, payload...)
	return append(out, jpg[2:]...)
}

func TestOrientationTag(t *testing.T) {
	jpg := encoded(t, 16, 8, true)
	if got := orientation(jpg); got != 1 {
		t.Errorf("no EXIF: orientation = %d, want 1", got)
	}
	for o := uint16(1); o <= 8; o++ {
		for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
			if got := orientation(withOrientation(t, jpg, o, order)); got != int(o) {
				t.Errorf("%v: orientation = %d, want %d", order, got, o)
			}
		}
	}
	if got := orientation(withOrientation(t, jpg, 9, binary.BigEndian)); got != 1 {
		t.Errorf("invalid tag value: orientation = %d, want 1", got)
	}
	truncated := withOrientation(t, jpg, 6, binary.BigEndian)[:20]
	if got := orientation(truncated); got != 1 {
		t.Errorf("truncated: orientation = %d, want 1", got)
	}
}

// TestOrient checks all eight orientations on a 3 × 2 picture:
//
//	a b c
//	d e f
func TestOrient(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for i := range 6 {
		src.Set(i%3, i/3, color.NRGBA{R: uint8('a' + i), A: 255})
	}
	want := map[int][]string{
		1: {"abc", "def"},
		2: {"cba", "fed"},
		3: {"fed", "cba"},
		4: {"def", "abc"},
		5: {"ad", "be", "cf"},
		6: {"da", "eb", "fc"},
		7: {"fc", "eb", "da"},
		8: {"cf", "be", "ad"},
	}
	for o, rows := range want {
		got := orient(src, o)
		b := got.Bounds()
		if b.Dx() != len(rows[0]) || b.Dy() != len(rows) {
			t.Errorf("orientation %d: size %v, want %d × %d", o, b.Size(), len(rows[0]), len(rows))
			continue
		}
		for y, row := range rows {
			for x := range len(row) {
				c, _ := color.NRGBAModel.Convert(got.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				if c.R != row[x] {
					t.Errorf("orientation %d: pixel (%d,%d) = %c, want %c", o, x, y, c.R, row[x])
				}
			}
		}
	}
}

// TestNormalizeIconAppliesOrientation: landscape with orientation 6 comes out portrait.
func TestNormalizeIconAppliesOrientation(t *testing.T) {
	jpg := withOrientation(t, encoded(t, 256, 128, true), 6, binary.BigEndian)
	out, err := NormalizeIcon(jpg)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if s := img.Bounds().Size(); s.X != 128 || s.Y != 256 {
		t.Errorf("size %v, want 128 × 256", s)
	}
}
