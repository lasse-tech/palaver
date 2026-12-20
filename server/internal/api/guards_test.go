// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIP(t *testing.T) {
	g := newGuards(DefaultTrustedProxies)
	cases := []struct {
		name, peer, forwarded, want string
	}{
		{"direct client", "203.0.113.7:5000", "", "203.0.113.7"},
		{"direct client cannot claim another address", "203.0.113.7:5000", "198.51.100.1", "203.0.113.7"},
		{"behind nginx", "127.0.0.1:40000", "198.51.100.1", "198.51.100.1"},
		// Last entry: appended by nginx.
		{"forged entry before the proxy's", "127.0.0.1:40000", "10.0.0.1, 198.51.100.1", "198.51.100.1"},
		{"behind nginx over IPv6", "[::1]:40000", "2001:db8::5", "2001:db8::5"},
		{"proxy without header", "127.0.0.1:40000", "", "127.0.0.1"},
		{"garbage header", "127.0.0.1:40000", "nonsense", "127.0.0.1"},
	}
	for _, c := range cases {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "/api/login", nil)
		r.RemoteAddr = c.peer
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := g.clientIP(r); got != netip.MustParseAddr(c.want) {
			t.Errorf("%s: clientIP = %v, want %s", c.name, got, c.want)
		}
	}
}

func TestIPKeyGroupsIPv6(t *testing.T) {
	a := ipKey(netip.MustParseAddr("2001:db8:1:2::1"))
	b := ipKey(netip.MustParseAddr("2001:db8:1:2:ffff::9"))
	c := ipKey(netip.MustParseAddr("2001:db8:1:3::1"))
	if a != b || a == c {
		t.Errorf("keys %q %q %q: want one per /64", a, b, c)
	}
	if k := ipKey(netip.MustParseAddr("198.51.100.1")); k != "198.51.100.1" {
		t.Errorf("IPv4 key = %q", k)
	}
}
