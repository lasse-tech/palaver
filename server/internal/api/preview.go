// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"bytes"
	"encoding/json"
	"net/url"
	"unicode/utf8"
)

// Link preview limits; built by the sender's client, checked here for the
// landing channel only. Same limits: client/src/renderer/lib/preview.ts.
const (
	maxPreviewURL         = 2048
	maxPreviewTitle       = 300
	maxPreviewDescription = 500
	maxPreviewSite        = 100
	maxPreviewImageBytes  = 20 << 10
	maxPreviewImageSide   = 2048
)

// linkPreview is what a message shows for its first link.
type linkPreview struct {
	URL         string        `json:"url"`
	Title       string        `json:"title,omitempty"`
	Description string        `json:"description,omitempty"`
	Site        string        `json:"site,omitempty"`
	Image       *previewImage `json:"image,omitempty"`
}

// previewImage is a small thumbnail, embedded as data.
type previewImage struct {
	Type   string `json:"type"`
	Data   []byte `json:"data"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// imageMagic maps accepted image types to their leading bytes; no SVG.
var imageMagic = map[string]func([]byte) bool{
	"image/jpeg": func(b []byte) bool { return bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}) },
	"image/png":  func(b []byte) bool { return bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) },
	"image/webp": func(b []byte) bool {
		return len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP"))
	},
}

// validPreview checks a preview and returns it re-encoded; nil input or
// JSON null means none.
func validPreview(raw json.RawMessage) (json.RawMessage, bool) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var p linkPreview
	if err := dec.Decode(&p); err != nil {
		return nil, false
	}
	u, err := url.Parse(p.URL)
	if err != nil || len(p.URL) > maxPreviewURL || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, false
	}
	if p.Title == "" && p.Description == "" {
		return nil, false
	}
	if !shortText(p.Title, maxPreviewTitle) || !shortText(p.Description, maxPreviewDescription) ||
		!shortText(p.Site, maxPreviewSite) {
		return nil, false
	}
	if img := p.Image; img != nil {
		magic, known := imageMagic[img.Type]
		if !known || len(img.Data) == 0 || len(img.Data) > maxPreviewImageBytes || !magic(img.Data) ||
			img.Width < 1 || img.Height < 1 || img.Width > maxPreviewImageSide || img.Height > maxPreviewImageSide {
			return nil, false
		}
	}
	out, err := json.Marshal(p)
	if err != nil {
		return nil, false
	}
	return out, true
}

func shortText(s string, limit int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit
}
