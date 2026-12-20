// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package avatar re-encodes uploaded pictures from decoded pixels (no metadata):
//   - profile pictures: a centred square of Size × Size pixels (Normalize)
//   - the server icon: the whole picture with its aspect ratio and
//     transparency, at most IconMaxSide on its longer side (NormalizeIcon)
package avatar

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
)

// Upload limits. Mirrored in client/src/renderer/lib/avatar.svelte.ts.
const (
	// MaxBytes is the largest accepted upload.
	MaxBytes = 5 << 20
	// MinSide: minimum profile picture side and server icon longer side.
	MinSide = 128
	// MaxSide bounds width and height before decoding (max 128 MiB decoded).
	MaxSide = 4096
	// Size is the edge length of a stored profile picture.
	Size = 256
	// IconMaxSide bounds the longer side of a stored server icon; never enlarged.
	IconMaxSide = 512
	// MaxScans bounds the scans of a progressive JPEG (encoders write about ten).
	MaxScans = 64
)

// Errors for uploads that do not meet the limits.
var (
	ErrFormat   = errors.New("not a PNG or JPEG image")
	ErrTooSmall = errors.New("image smaller than the minimum")
	// ErrIconTooSmall: the longer side of a server icon is below MinSide.
	ErrIconTooSmall = errors.New("icon smaller than the minimum")
	ErrTooLarge     = errors.New("image dimensions above the maximum")
)

// decode checks the header against the limits, then decodes a PNG or JPEG;
// also returns the EXIF orientation (1 for PNG). small reports dimensions
// below the minimum.
func decode(data []byte, small func(w, h int) bool) (image.Image, int, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") {
		return nil, 0, ErrFormat
	}
	if small(cfg.Width, cfg.Height) {
		return nil, 0, ErrTooSmall
	}
	if cfg.Width > MaxSide || cfg.Height > MaxSide {
		return nil, 0, ErrTooLarge
	}
	if format == "png" {
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, 0, ErrFormat
		}
		return img, 1, nil
	}
	// Each progressive scan is a pass over the whole picture: bounded before decoding.
	if jpegScans(data) > MaxScans {
		return nil, 0, ErrFormat
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, ErrFormat
	}
	return img, orientation(data), nil
}

// jpegScans counts the scans (SOS segments) of a JPEG; MaxScans+1 once it
// is past MaxScans or the structure breaks off.
func jpegScans(data []byte) int {
	scans := 0
	for i := 2; i+1 < len(data); {
		if data[i] != 0xFF {
			i++ // entropy-coded data
			continue
		}
		marker := data[i+1]
		switch {
		case marker == 0x00 || marker == 0xFF || (marker >= 0xD0 && marker <= 0xD7):
			i++ // stuffed byte, fill byte, restart marker
			continue
		case marker == markerEOI:
			return scans
		case marker == markerSOS:
			if scans++; scans > MaxScans {
				return scans
			}
		}
		if i+4 > len(data) {
			return MaxScans + 1
		}
		i += 2 + int(binary.BigEndian.Uint16(data[i+2:]))
	}
	return scans
}

func encode(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encode picture: %w", err)
	}
	return out.Bytes(), nil
}

// Normalize crops a profile picture to a centred square, scales it to
// Size × Size, turns it upright and returns it as PNG.
func Normalize(data []byte) ([]byte, error) {
	src, o, err := decode(data, func(w, h int) bool { return w < MinSide || h < MinSide })
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	x0 := b.Min.X + (b.Dx()-side)/2
	y0 := b.Min.Y + (b.Dy()-side)/2
	crop := image.Rect(x0, y0, x0+side, y0+side)

	dst := image.NewNRGBA(image.Rect(0, 0, Size, Size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
	return encode(orient(dst, o))
}

// NormalizeIcon returns a server icon as PNG with aspect ratio and
// transparency, scaled down to IconMaxSide if larger, turned upright.
func NormalizeIcon(data []byte) ([]byte, error) {
	src, o, err := decode(data, func(w, h int) bool { return max(w, h) < MinSide })
	if errors.Is(err, ErrTooSmall) {
		return nil, ErrIconTooSmall
	}
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if longer := max(w, h); longer > IconMaxSide {
		w = max(1, w*IconMaxSide/longer)
		h = max(1, h*IconMaxSide/longer)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return encode(orient(dst, o))
}
