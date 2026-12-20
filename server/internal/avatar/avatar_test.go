// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package avatar

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func encoded(t *testing.T, w, h int, asJPEG bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, h/2, color.RGBA{R: 255, A: 255})
	}
	var buf bytes.Buffer
	var err error
	if asJPEG {
		err = jpeg.Encode(&buf, img, nil)
	} else {
		err = png.Encode(&buf, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNormalize(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"landscape png", encoded(t, 640, 200, false), nil},
		{"jpeg", encoded(t, 300, 300, true), nil},
		{"minimum", encoded(t, MinSide, MinSide, false), nil},
		{"too small", encoded(t, MinSide-1, 400, false), ErrTooSmall},
		{"too large", encoded(t, MaxSide+1, 200, false), ErrTooLarge},
		{"not an image", []byte("GIF89a nope"), ErrFormat},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := Normalize(c.data)
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if c.want != nil {
				return
			}
			img, format, err := image.Decode(bytes.NewReader(out))
			if err != nil || format != "png" {
				t.Fatalf("output is not a PNG: %v %q", err, format)
			}
			if b := img.Bounds(); b.Dx() != Size || b.Dy() != Size {
				t.Fatalf("output is %v, want %d×%d", b, Size, Size)
			}
		})
	}
}

func TestNormalizeIcon(t *testing.T) {
	cases := []struct {
		name    string
		data    []byte
		wantW   int
		wantH   int
		wantErr error
	}{
		{"wide logo kept whole", encoded(t, 900, 300, false), IconMaxSide, IconMaxSide / 3, nil},
		{"small icon not enlarged", encoded(t, 200, 150, false), 200, 150, nil},
		{"thin but long enough", encoded(t, 128, 40, false), 128, 40, nil},
		{"too small", encoded(t, 100, 100, false), 0, 0, ErrIconTooSmall},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := NormalizeIcon(c.data)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
			if c.wantErr != nil {
				return
			}
			img, err := png.Decode(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if b := img.Bounds(); b.Dx() != c.wantW || b.Dy() != c.wantH {
				t.Fatalf("output is %d×%d, want %d×%d", b.Dx(), b.Dy(), c.wantW, c.wantH)
			}
			// transparent apart from one line
			if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
				t.Fatalf("corner alpha = %d, want transparent", a)
			}
		})
	}
}

func TestJPEGScans(t *testing.T) {
	if n := jpegScans(encoded(t, 300, 200, true)); n != 1 {
		t.Errorf("baseline JPEG: %d scans, want 1", n)
	}
	// Only the segment structure: SOI, MaxScans+1 empty scans, EOI.
	data := []byte{0xFF, markerSOI}
	for range MaxScans + 1 {
		data = append(data, 0xFF, markerSOS, 0x00, 0x02, 0x12, 0xFF, 0x00)
	}
	data = append(data, 0xFF, markerEOI)
	if n := jpegScans(data); n <= MaxScans {
		t.Errorf("%d scans counted, want more than %d", n, MaxScans)
	}
}
