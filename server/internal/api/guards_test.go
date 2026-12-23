// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lasse-tech/palaver/server/internal/store"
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

// IPv6: a /64 is one source, a /48 gets wideFactor times as much; IPv4: the address.
func TestNetLimiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newNetLimiter(2, time.Minute)
		took := func(addr string) bool {
			ok, _ := l.Take(sourceOf(netip.MustParseAddr(addr)))
			return ok
		}
		if !took("2001:db8:1:1::1") || !took("2001:db8:1:1:ffff::9") || took("2001:db8:1:1::2") {
			t.Error("want 2 per /64")
		}
		n := 0
		for i := range 50 {
			if took(fmt.Sprintf("2001:db8:1:%x::1", i+2)) {
				n++
			}
		}
		if n != 2*wideFactor-2 {
			t.Errorf("rest of the /48: %d, want %d", n, 2*wideFactor-2)
		}
		if !took("2001:db8:2:1::1") {
			t.Error("another /48 is limited too")
		}
		for i := range 50 {
			if !took(fmt.Sprintf("198.51.100.%d", i)) {
				t.Fatal("IPv4 neighbours share a limit")
			}
		}
	})
}

func TestEventsSignInPerNet(t *testing.T) {
	h := newHub()
	var open []source
	for i := range 60 {
		if f := sourceOf(netip.MustParseAddr(fmt.Sprintf("2001:db8:1:%x::1", i))); h.beginSignIn(f) {
			open = append(open, f)
		}
	}
	if len(open) != eventsSigningInPerIP*wideFactor {
		t.Errorf("one /48 holds %d places", len(open))
	}
	if !h.beginSignIn(sourceOf(netip.MustParseAddr("198.51.100.1"))) {
		t.Error("no place left for others")
	}
	h.endSignIn(sourceOf(netip.MustParseAddr("198.51.100.1")))
	for _, f := range open {
		h.endSignIn(f)
	}
	if len(h.pending) != 0 {
		t.Errorf("pending after all are gone: %v", h.pending)
	}
}

// Writes: the burst, then 429 with Retry-After; one account's limit leaves others alone.
func TestPerAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &Server{guards: newGuards(nil)}
		h := s.perAccount(s.guards.messages, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
		})
		post := func(user int64) *httptest.ResponseRecorder {
			ctx := context.WithValue(t.Context(), ctxKey{}, principal{user: store.User{ID: user}})
			w := httptest.NewRecorder()
			h(w, httptest.NewRequestWithContext(ctx, http.MethodPost, "/", nil))
			return w
		}
		for i := range messageBurst {
			if w := post(1); w.Code != http.StatusCreated {
				t.Fatalf("message %d: %d", i+1, w.Code)
			}
		}
		if w := post(1); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "3" {
			t.Errorf("over the burst: %d, Retry-After %q", w.Code, w.Header().Get("Retry-After"))
		}
		if w := post(2); w.Code != http.StatusCreated {
			t.Errorf("other account: %d", w.Code)
		}
		time.Sleep(messageEvery)
		if w := post(1); w.Code != http.StatusCreated {
			t.Errorf("after %v: %d", messageEvery, w.Code)
		}
	})
}
