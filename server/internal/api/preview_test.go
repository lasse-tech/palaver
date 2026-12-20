// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestValidPreview(t *testing.T) {
	jpeg := base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2, 3})
	svg := base64.StdEncoding.EncodeToString([]byte("<svg onload=alert(1)>"))
	for _, c := range []struct {
		json string
		ok   bool
	}{
		{``, true},
		{`null`, true},
		{`{"url":"https://example.org/a","title":"A"}`, true},
		{`{"url":"https://example.org/a","title":"A","image":{"type":"image/jpeg","data":"` + jpeg +
			`","width":10,"height":10}}`, true},
		{`{"url":"javascript:alert(1)","title":"A"}`, false},
		{`{"url":"https://example.org/a"}`, false},
		{`{"url":"https://example.org/a","title":"A","extra":1}`, false},
		{`{"url":"https://example.org/a","title":"A","image":{"type":"image/svg+xml","data":"` + svg +
			`","width":10,"height":10}}`, false},
		{`{"url":"https://example.org/a","title":"A","image":{"type":"image/png","data":"` + jpeg +
			`","width":10,"height":10}}`, false},
	} {
		if _, ok := validPreview(json.RawMessage(c.json)); ok != c.ok {
			t.Errorf("validPreview(%s) = %v, want %v", c.json, ok, c.ok)
		}
	}
}
