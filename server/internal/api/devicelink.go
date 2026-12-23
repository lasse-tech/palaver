// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/lasse-tech/palaver/server/internal/auth"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// Signing in another device by QR code (docs/e2ee.md, "Signing in another
// device"): the new device opens a link and shows its id and a public key as
// a QR code; a signed-in device approves the link with the identity key
// sealed to that public key; the new device claims a fresh session and the
// sealed key. palaverd never sees the identity key. Links live in memory only.

const (
	// deviceLinkLifetime is how long a link waits for approval and claim.
	deviceLinkLifetime = 5 * time.Minute

	// deviceLinkWait is how long a claim waits for the approval.
	deviceLinkWait = 25 * time.Second

	// maxDeviceLinks caps the open links.
	maxDeviceLinks = 1000

	// maxDeviceLinksPerIP caps the open links per address (IPv6: /64), so
	// a few addresses cannot fill the table.
	maxDeviceLinksPerIP = 5

	// maxSealedIdentity caps the sealed identity key (base64).
	maxSealedIdentity = 512
)

type deviceLink struct {
	secret  []byte
	expires time.Time
	// from is the creating source.
	from source

	// approved closes once a signed-in device has approved the link.
	approved chan struct{}
	user     store.User
	sealed   string

	// parent is the hash of the approving session; the session itself is
	// created at claim time, so an unclaimed link leaves nothing behind.
	parent []byte

	// waiting: a claim is waiting for the approval; one at a time.
	waiting bool
}

type deviceLinks struct {
	mu    sync.Mutex
	links map[string]*deviceLink
}

func newDeviceLinks() *deviceLinks {
	return &deviceLinks{links: map[string]*deviceLink{}}
}

// prune drops expired links; mu held.
func (d *deviceLinks) prune(now time.Time) {
	for id, l := range d.links {
		if now.After(l.expires) {
			delete(d.links, id)
		}
	}
}

func randomID(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf) // never fails (crypto/rand)
	return base64.RawURLEncoding.EncodeToString(buf)
}

type deviceLinkResponse struct {
	ID string `json:"id"`

	// Secret claims the link; it stays on the new device, never in the QR code.
	Secret string `json:"secret"`
}

// open counts the links created from from.near and from.wide; mu held.
func (d *deviceLinks) open(from source) (near, wide int) {
	for _, l := range d.links {
		if l.from.near == from.near {
			near++
		}
		if from.wide != "" && l.from.wide == from.wide {
			wide++
		}
	}
	return near, wide
}

// handleCreateDeviceLink opens a link for a device that wants to sign in.
func (s *Server) handleCreateDeviceLink(w http.ResponseWriter, r *http.Request) {
	id, secret := randomID(16), randomID(32)
	from := s.guards.source(r)
	d := s.deviceLinks
	d.mu.Lock()
	d.prune(time.Now())
	if near, wide := d.open(from); near >= maxDeviceLinksPerIP || wide >= maxDeviceLinksPerIP*wideFactor {
		d.mu.Unlock()
		writeError(w, http.StatusTooManyRequests, "too_many_requests")
		return
	}
	if len(d.links) >= maxDeviceLinks {
		d.mu.Unlock()
		writeError(w, http.StatusServiceUnavailable, "too_many_requests")
		return
	}
	d.links[id] = &deviceLink{
		secret:   []byte(secret),
		expires:  time.Now().Add(deviceLinkLifetime),
		from:     from,
		approved: make(chan struct{}),
	}
	d.mu.Unlock()
	writeJSON(w, http.StatusCreated, deviceLinkResponse{ID: id, Secret: secret})
}

// handleApproveDeviceLink signs the caller in on the link's device: a new
// session for the caller's account (created when the new device claims it), handed out with the sealed identity key.
func (s *Server) handleApproveDeviceLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sealed string `json:"sealed"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Sealed == "" || len(req.Sealed) > maxSealedIdentity {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if _, err := base64.StdEncoding.DecodeString(req.Sealed); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	p := caller(r.Context())
	parent := auth.HashToken(p.token)
	// A session that came from a link cannot mint further sessions.
	if grand, err := s.store.SessionParent(r.Context(), parent); err != nil {
		internalError(w, r, err)
		return
	} else if grand != nil {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	d := s.deviceLinks
	d.mu.Lock()
	defer d.mu.Unlock()
	d.prune(time.Now())
	l, ok := d.links[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "device_link_expired")
		return
	}
	if l.parent != nil {
		writeError(w, http.StatusConflict, "device_link_used")
		return
	}
	l.user, l.sealed, l.parent = p.user, req.Sealed, parent
	close(l.approved)
	s.audit(r, auditDeviceLinked)
	w.WriteHeader(http.StatusNoContent)
}

// handleCancelDeviceLink drops a link the caller's session approved and
// nobody has claimed yet; unknown or foreign links: 204 as well.
func (s *Server) handleCancelDeviceLink(w http.ResponseWriter, r *http.Request) {
	parent := auth.HashToken(caller(r.Context()).token)
	d := s.deviceLinks
	d.mu.Lock()
	if l, ok := d.links[r.PathValue("id")]; ok && l.parent != nil && subtle.ConstantTimeCompare(l.parent, parent) == 1 {
		delete(d.links, r.PathValue("id"))
	}
	d.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

type deviceLinkClaim struct {
	Token  string     `json:"token"`
	User   store.User `json:"user"`
	Sealed string     `json:"sealed"`
}

// handleClaimDeviceLink waits up to deviceLinkWait for the approval; 202:
// not yet, ask again. A claimed link is gone. Not rate limited per IP: the
// new device asks until approved, and the secret cannot be guessed.
func (s *Server) handleClaimDeviceLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Secret string `json:"secret"`
	}
	if !decode(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	d := s.deviceLinks
	d.mu.Lock()
	d.prune(time.Now())
	l, ok := d.links[id]
	valid := ok && subtle.ConstantTimeCompare(l.secret, []byte(req.Secret)) == 1
	busy := valid && l.waiting
	if valid && !busy {
		l.waiting = true
	}
	d.mu.Unlock()
	if !valid {
		writeError(w, http.StatusNotFound, "device_link_expired")
		return
	}
	if busy {
		writeError(w, http.StatusConflict, "device_link_used")
		return
	}
	defer func() {
		d.mu.Lock()
		l.waiting = false
		d.mu.Unlock()
	}()
	select {
	case <-l.approved:
	case <-time.After(deviceLinkWait):
		w.WriteHeader(http.StatusAccepted)
		return
	case <-r.Context().Done():
		return
	}
	d.mu.Lock()
	_, still := d.links[id]
	delete(d.links, id)
	d.mu.Unlock()
	if !still {
		writeError(w, http.StatusNotFound, "device_link_expired")
		return
	}
	token, hash := auth.NewToken()
	err := s.store.CreateLinkedSession(r.Context(), l.user.ID, hash, l.parent, time.Now().Add(SessionLifetime))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "device_link_expired")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditLogin, actor(l.user.ID, l.user.DisplayName), detail("via", "device_link"))
	writeJSON(w, http.StatusOK, deviceLinkClaim{Token: token, User: l.user, Sealed: l.sealed})
}
