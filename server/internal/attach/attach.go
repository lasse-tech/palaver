// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package attach checks message attachments (images, videos, text,
// Markdown) by content and fixes the served type; never HTML or script.
// Stored unencrypted (docs/e2ee.md).
package attach

import (
	"bytes"
	"errors"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits.
const (
	// MaxBytes is the largest accepted file (25 MiB).
	MaxBytes = 25 << 20
	// MaxFiles is how many files one message may carry.
	MaxFiles = 10
	// MaxNameRunes is the longest kept file name.
	MaxNameRunes = 200
	// MaxPosterBytes is the largest video still (64 KiB, nginx default body size).
	MaxPosterBytes = 64 << 10
)

// Kinds of attachment.
const (
	KindImage    = "image"
	KindVideo    = "video"
	KindText     = "text"
	KindMarkdown = "markdown"
)

// Info is what Check found out about a file.
type Info struct {
	Kind string
	// Type is the Content-Type the file is served with.
	Type string
}

// ErrUnsupported means the file is none of the accepted kinds.
var ErrUnsupported = errors.New("unsupported file type")

// media are the accepted image and video types as http.DetectContentType
// reports them. No SVG.
var media = map[string]string{
	"image/png":  KindImage,
	"image/jpeg": KindImage,
	"image/gif":  KindImage,
	"image/webp": KindImage,
	"video/mp4":  KindVideo,
	"video/webm": KindVideo,
}

// posterTypes are the accepted types of a video's still picture.
var posterTypes = map[string]bool{"image/jpeg": true, "image/webp": true}

// CheckPoster returns the type of a video still (JPEG or WebP by signature); ErrUnsupported otherwise.
func CheckPoster(data []byte) (string, error) {
	detected, _, _ := strings.Cut(http.DetectContentType(data), ";")
	if len(data) == 0 || !posterTypes[detected] {
		return "", ErrUnsupported
	}
	return detected, nil
}

// markdownExt are the file name endings of Markdown documents.
var markdownExt = []string{".md", ".markdown"}

// Check classifies a file: images and videos by signature, otherwise UTF-8
// text without control characters except \t \n \r \f, served as text/plain.
func Check(name string, data []byte) (Info, error) {
	if len(data) == 0 {
		return Info{}, ErrUnsupported
	}
	detected, _, _ := strings.Cut(http.DetectContentType(data), ";")
	if kind, ok := media[detected]; ok {
		return Info{Kind: kind, Type: detected}, nil
	}
	if !isText(data) {
		return Info{}, ErrUnsupported
	}
	kind := KindText
	ext := strings.ToLower(path.Ext(name))
	for _, e := range markdownExt {
		if ext == e {
			kind = KindMarkdown
		}
	}
	return Info{Kind: kind, Type: "text/plain; charset=utf-8"}, nil
}

// isText reports whether data is UTF-8 text (a byte order mark allowed).
func isText(data []byte) bool {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return false
	}
	for _, r := range string(data) {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' && r != '\f' {
			return false
		}
	}
	return true
}

// CleanName returns the last path element without control or format
// characters, at most MaxNameRunes long; "file" if empty.
func CleanName(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	name = path.Base(name)
	var b strings.Builder
	n := 0
	for _, r := range name {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError || r == '"' {
			continue
		}
		if n == MaxNameRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	out := strings.TrimSpace(b.String())
	if out == "" || out == "." || out == ".." || out == "/" {
		return "file"
	}
	return out
}
