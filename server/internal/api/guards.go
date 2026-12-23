// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/lasse-tech/palaver/server/internal/auth"
	"github.com/lasse-tech/palaver/server/internal/ratelimit"
)

// Rate limits and concurrency bounds for sign-in, hashing and pictures.
const (
	// Per IP (IPv6: /64): ipBurst sign-in requests, then one per ipEvery.
	ipBurst = 30
	ipEvery = 3 * time.Second
	// wideFactor: an IPv6 /48 gets this many times the limits of a /64.
	wideFactor = 4
	// Per username and IP (IPv6: /64): userBurst failed logins or backup keys,
	// then one per userEvery; per session for checkCurrentSecret.
	userBurst = 10
	userEvery = time.Minute
	// hashSlots concurrent password hashes; wait up to hashWait for a slot.
	hashSlots = 4
	hashWait  = 10 * time.Second
	// busyRetry: Retry-After when no hash slot frees up.
	busyRetry = 2 * time.Second
	// pictureSlots concurrent picture decodes; wait up to pictureWait.
	pictureSlots = 2
	pictureWait  = 5 * time.Second
	// Per account: uploadBurst picture uploads, then one per uploadEvery.
	uploadBurst = 5
	uploadEvery = time.Minute
	// Per account and channel: dropBurst reports of unopenable keys, then one per dropEvery.
	dropBurst = 5
	dropEvery = time.Minute
	// Per account: messageBurst messages sent or edited, then one per messageEvery.
	messageBurst = 30
	messageEvery = 3 * time.Second
	// Per account: reactionBurst reactions, then one per reactionEvery.
	reactionBurst = 60
	reactionEvery = time.Second
	// Per account: ringBurst calls started, then one per ringEvery.
	ringBurst = 5
	ringEvery = time.Minute
	// Per account: profileBurst changes of the display name, as many of the
	// status line, then one per profileEvery each.
	profileBurst = 5
	profileEvery = time.Minute
	// fileSlots concurrent attachment uploads and copies (bodies up to
	// attach.MaxBytes in memory); wait up to fileWait.
	fileSlots = 4
	fileWait  = 30 * time.Second
)

// DefaultTrustedProxies is localhost (nginx, INSTALL.md).
var DefaultTrustedProxies = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("::1/128"),
}

// guards bundles the server's rate limits.
type guards struct {
	trusted []netip.Prefix
	ip      *netLimiter
	user    *netLimiter
	hashes  *ratelimit.Gate
	// events: event connections per IP (eventsBurst).
	events *netLimiter
	// uploads: picture uploads per account; pictures: decode slots.
	uploads  *ratelimit.Limiter
	pictures *ratelimit.Gate
	// files: attachment upload and copy slots.
	files *ratelimit.Gate
	// drops: reports of unopenable channel keys (each makes every member reseal).
	drops *ratelimit.Limiter
	// Writes per account (perAccount).
	messages, reactions, ringing, displayNames, statusTexts *ratelimit.Limiter
}

func newGuards(trusted []netip.Prefix) *guards {
	return &guards{
		trusted:  trusted,
		ip:       newNetLimiter(ipBurst, ipEvery),
		user:     newNetLimiter(userBurst, userEvery),
		hashes:   ratelimit.NewGate(hashSlots, hashWait),
		events:   newNetLimiter(eventsBurst, eventsEvery),
		uploads:  ratelimit.New(uploadBurst, uploadEvery),
		pictures: ratelimit.NewGate(pictureSlots, pictureWait),
		files:    ratelimit.NewGate(fileSlots, fileWait),
		drops:    ratelimit.New(dropBurst, dropEvery),

		messages:     ratelimit.New(messageBurst, messageEvery),
		reactions:    ratelimit.New(reactionBurst, reactionEvery),
		ringing:      ratelimit.New(ringBurst, ringEvery),
		displayNames: ratelimit.New(profileBurst, profileEvery),
		statusTexts:  ratelimit.New(profileBurst, profileEvery),
	}
}

// clientIP is the request's address; behind a trusted proxy the last
// X-Forwarded-For entry.
func (g *guards) clientIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	peer = peer.Unmap()
	if !g.trustedPeer(peer) {
		return peer
	}
	forwarded := r.Header.Values("X-Forwarded-For")
	if len(forwarded) == 0 {
		return peer
	}
	entries := strings.Split(forwarded[len(forwarded)-1], ",")
	if a, err := netip.ParseAddr(strings.TrimSpace(entries[len(entries)-1])); err == nil {
		return a.Unmap()
	}
	return peer
}

func (g *guards) trustedPeer(a netip.Addr) bool {
	for _, p := range g.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// source is what the per-address limits count by.
type source struct {
	// near is the address, for IPv6 its /64.
	near string
	// wide is the IPv6 address's /48, what one customer may hold; IPv4: "".
	wide string
}

// sourceOf returns the source of an address.
func sourceOf(a netip.Addr) source {
	if a.Is6() {
		near, err := a.Prefix(64)
		wide, err2 := a.Prefix(48)
		if err == nil && err2 == nil {
			return source{near: near.String(), wide: wide.String()}
		}
	}
	return source{near: a.String()}
}

// with prefixes both keys.
func (f source) with(prefix string) source {
	f.near = prefix + f.near
	if f.wide != "" {
		f.wide = prefix + f.wide
	}
	return f
}

// source is the request's source.
func (g *guards) source(r *http.Request) source {
	return sourceOf(g.clientIP(r))
}

// netLimiter limits per source: near, and wide with wideFactor times as much.
type netLimiter struct {
	near, wide *ratelimit.Limiter
}

func newNetLimiter(burst int, every time.Duration) *netLimiter {
	return &netLimiter{
		near: ratelimit.New(burst, every),
		wide: ratelimit.New(burst*wideFactor, every/wideFactor),
	}
}

// Take uses one token of each of f's buckets, or none.
func (l *netLimiter) Take(f source) (bool, time.Duration) {
	ok, wait := l.near.Take(f.near)
	if !ok || f.wide == "" {
		return ok, wait
	}
	if ok, wait = l.wide.Take(f.wide); !ok {
		l.near.Refund(f.near)
	}
	return ok, wait
}

// Refund gives back what Take used.
func (l *netLimiter) Refund(f source) {
	l.near.Refund(f.near)
	if f.wide != "" {
		l.wide.Refund(f.wide)
	}
}

// failureKey is the failed-sign-in bucket for username (case-insensitive) and
// the request's source.
func (s *Server) failureKey(r *http.Request, username string) source {
	return s.guards.source(r).with("user:" + strings.ToLower(username) + "|")
}

// sessionFailureKey is the bucket of failed password checks of one session,
// given its token hash. Sessions minted through a device link use the bucket
// of the session that approved it (store.SessionParent), so new sessions never
// bring a fresh budget.
func sessionFailureKey(hash []byte) source {
	return source{near: "session:" + string(hash)}
}

// writeTooMany answers 429 with the seconds until the next try.
func writeTooMany(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
	writeError(w, http.StatusTooManyRequests, "too_many_requests")
}

// limited guards a sign-in endpoint with the per-IP limit.
func (s *Server) limited(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := s.guards.ip.Take(s.guards.source(r)); !ok {
			writeTooMany(w, wait)
			return
		}
		h(w, r)
	}
}

// perAccount guards a write with a per-account limit; inside authed.
func (s *Server) perAccount(l *ratelimit.Limiter, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := l.Take(strconv.FormatInt(caller(r.Context()).user.ID, 10)); !ok {
			writeTooMany(w, wait)
			return
		}
		h(w, r)
	}
}

// attempt is a login, backup key or password check that holds one token of
// its failure budget while it runs, so parallel tries cannot overrun it.
type attempt struct {
	s      *Server
	key    source
	failed bool
}

// tryAttempt takes a token of key's failure budget; otherwise answers 429.
// Call done when the check is over.
func (s *Server) tryAttempt(w http.ResponseWriter, key source) (*attempt, bool) {
	ok, wait := s.guards.user.Take(key)
	if !ok {
		writeTooMany(w, wait)
		return nil, false
	}
	return &attempt{s: s, key: key}, true
}

// fail keeps the token: the check failed.
func (a *attempt) fail() {
	a.failed = true
}

// done gives the token back unless the check failed.
func (a *attempt) done() {
	if !a.failed {
		a.s.guards.user.Refund(a.key)
	}
}

// hashPassword hashes in one of the limited slots.
func (s *Server) hashPassword(ctx context.Context, secret string) (string, error) {
	leave, err := s.guards.hashes.Enter(ctx)
	if err != nil {
		return "", err
	}
	defer leave()
	return auth.HashPassword(secret)
}

// verifyPassword checks a secret against a hash in one of the limited slots.
func (s *Server) verifyPassword(ctx context.Context, secret, hash string) (bool, error) {
	leave, err := s.guards.hashes.Enter(ctx)
	if err != nil {
		return false, err
	}
	defer leave()
	return auth.VerifyPassword(secret, hash)
}

// gateFailed answers an error from a Gate: 429 when busy, nothing when the
// client is gone, else 500.
func gateFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ratelimit.ErrBusy):
		writeTooMany(w, busyRetry)
	case errors.Is(err, context.Canceled):
	default:
		internalError(w, r, err)
	}
}
