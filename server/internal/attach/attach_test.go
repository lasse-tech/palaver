// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package attach

import (
	"errors"
	"testing"
)

func TestCheck(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	mp4 := []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom")
	cases := []struct {
		name, file string
		data       []byte
		kind       string
		err        error
	}{
		{"png", "a.png", png, KindImage, nil},
		{"png named txt", "a.txt", png, KindImage, nil},
		{"mp4", "clip.mp4", mp4, KindVideo, nil},
		{"text", "notes.txt", []byte("hello\nworld\t!"), KindText, nil},
		{"markdown", "README.MD", []byte("# Title\n"), KindMarkdown, nil},
		{"html is text", "x.html", []byte("<script>alert(1)</script>"), KindText, nil},
		{"svg", "x.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), KindText, nil},
		{"binary", "x.bin", []byte("\x00\x01\x02"), "", ErrUnsupported},
		{"latin1", "x.txt", []byte("gr\xfc\xdf"), "", ErrUnsupported},
		{"empty", "x.txt", nil, "", ErrUnsupported},
	}
	for _, c := range cases {
		info, err := Check(c.file, c.data)
		if !errors.Is(err, c.err) || info.Kind != c.kind {
			t.Errorf("%s: got %q, %v; want %q, %v", c.name, info.Kind, err, c.kind, c.err)
		}
		if info.Kind == KindText && info.Type != "text/plain; charset=utf-8" {
			t.Errorf("%s: served as %q", c.name, info.Type)
		}
	}
}

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"photo.png":           "photo.png",
		"../../etc/passwd":    "passwd",
		`C:\Users\x\clip.mp4`: "clip.mp4",
		"evil\u202Egnp.exe":   "evilgnp.exe",
		"a\"b\n.txt":          "ab.txt",
		"":                    "file",
		"..":                  "file",
	}
	for in, want := range cases {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckPoster(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"jpeg", []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), "image/jpeg"},
		{"webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "image/webp"},
		{"png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), ""},
		{"empty", nil, ""},
	}
	for _, c := range cases {
		got, err := CheckPoster(c.data)
		if got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s: got %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}
