// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/lasse-tech/palaver/server/internal/dogan"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// DoganReport gathers the heartbeat for Dogan (internal/dogan): counts and
// health only; unknown values omitted.
func (s *Server) DoganReport(ctx context.Context) dogan.Heartbeat {
	openReg := s.opts.OpenRegistration
	hb := dogan.Heartbeat{Server: dogan.ServerInfo{
		Version:          s.opts.Version,
		StartedAt:        s.startedAt.UTC().Format(time.RFC3339),
		OpenRegistration: &openReg,
		LiveKitURL:       s.voice.URL(),
		Go:               runtime.Version(),
		OS:               runtime.GOOS,
		Arch:             runtime.GOARCH,
	}}
	if name, err := s.store.ServerName(ctx); err == nil {
		hb.Server.Name = name
	}
	switch icon, _, err := s.store.ServerIcon(ctx); {
	case err == nil:
		hb.Icon = icon
	case !errors.Is(err, store.ErrNotFound):
		slog.WarnContext(ctx, "Dogan: server icon", "err", err)
	}

	if f, err := s.store.DoganFigures(ctx); err != nil {
		slog.WarnContext(ctx, "Dogan: database figures", "err", err)
	} else {
		ms := float64(f.DBLatency.Microseconds()) / 1000
		hb.Usage.Accounts, hb.Usage.AccountsPending = &f.Accounts, &f.AccountsPending
		hb.Usage.Messages24h, hb.Usage.AttachmentsBytes = &f.Messages24h, &f.AttachmentsBytes
		hb.Usage.VoiceChannels = &f.VoiceChannels
		hb.Health.DBLatencyMs, hb.Health.DBSizeBytes, hb.Health.SchemaVersion = &ms, &f.DBSizeBytes, f.SchemaVersion
	}

	online := s.presence.visibleOnline()
	hb.Usage.Online = &online

	rooms, err := s.voice.Occupancy(ctx)
	liveKitOK := err == nil
	hb.Health.LiveKitOK = &liveKitOK
	if liveKitOK {
		var active, inVoice, sharing int64
		for _, people := range rooms {
			if len(people) > 0 {
				active++
			}
			for _, p := range people {
				inVoice++
				if p.Sharing {
					sharing++
				}
			}
		}
		roomCount := int64(len(rooms))
		hb.Usage.InVoice, hb.Usage.VoiceChannelsActive, hb.Usage.ScreenShares = &inVoice, &active, &sharing
		hb.Health.LiveKitRooms = &roomCount
	}

	requests, errors := s.requests.last5m(time.Now())
	conns := int64(s.events.count())
	hb.Health.Requests5m, hb.Health.Errors5xx5m, hb.Health.EventConnections = &requests, &errors, &conns
	return hb
}

// visibleOnline counts users shown as online to others (invisible excluded).
func (p *presence) visibleOnline() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	var n int64
	for id := range p.seen {
		if st := p.combined(id); st != statusOffline && st != statusInvisible {
			n++
		}
	}
	return n
}

// requestCounter counts requests and 5xx answers per minute over five
// minutes.
type requestCounter struct {
	mu      sync.Mutex
	buckets [5]requestBucket
}

type requestBucket struct {
	minute           int64
	requests, errors int64
}

func (c *requestCounter) add(now time.Time, failed bool) {
	minute := now.Unix() / 60
	c.mu.Lock()
	defer c.mu.Unlock()
	b := &c.buckets[minute%int64(len(c.buckets))]
	if b.minute != minute {
		*b = requestBucket{minute: minute}
	}
	b.requests++
	if failed {
		b.errors++
	}
}

func (c *requestCounter) last5m(now time.Time) (requests, errors int64) {
	minute := now.Unix() / 60
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, b := range c.buckets {
		if minute-b.minute < int64(len(c.buckets)) {
			requests += b.requests
			errors += b.errors
		}
	}
	return requests, errors
}

// statusRecorder records the response status code; Unwrap for
// http.ResponseController.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// consentText is the consent text version (client: dogan.* in
// lib/i18n/).
const consentText = 2

// listingText is the listing text version (client: dogan.listing* in
// lib/i18n/).
const listingText = 4

// doganInfo is what the owner's settings show about Dogan.
type doganInfo struct {
	// Available: PALAVER_DOGAN_URL is not "off".
	Available bool `json:"available"`
	// State: off or dogan.State.
	State string `json:"state"`
	// ConsentAt: last decision by the owner or palaverd.env.
	ConsentAt *time.Time `json:"consent_at"`
	URL       string     `json:"dogan_url,omitempty"`
	// PublicURL: address Dogan probes; empty until known.
	PublicURL string `json:"public_url,omitempty"`
	// Configured: PALAVER_DOGAN_ENROLL set.
	Configured bool `json:"configured"`
	// Text: expected consent text version.
	Text int `json:"text"`
	// Listed: on Dogan's public list of outposts.
	Listed   bool       `json:"listed"`
	ListedAt *time.Time `json:"listed_at"`
	// ListingText: expected listing text version.
	ListingText int `json:"listing_text"`
	// Share: counts released to Dogan.
	Share store.DoganShare `json:"share"`
}

// requireOwner answers 403 unless the caller is the server's owner.
func (s *Server) requireOwner(w http.ResponseWriter, r *http.Request) bool {
	owner, err := s.store.ServerOwner(r.Context())
	if err != nil {
		internalError(w, r, err)
		return false
	}
	if owner == 0 || owner != caller(r.Context()).user.ID {
		writeError(w, http.StatusForbidden, "not_owner")
		return false
	}
	return true
}

func (s *Server) doganInfo(ctx context.Context) (doganInfo, error) {
	d := s.opts.Dogan
	if d == nil {
		return doganInfo{State: "off", Text: consentText, ListingText: listingText,
			Share: store.DoganShare{Accounts: true, Online: true, Voice: true, Streams: true}}, nil
	}
	link, err := s.store.DoganLink(ctx, doganSeed())
	if err != nil {
		return doganInfo{}, err
	}
	public := d.PublicURL()
	if public == "" {
		public = link.PublicURL
	}
	return doganInfo{
		Available: true, State: string(d.State()), ConsentAt: link.ConsentAt, URL: d.URL(), PublicURL: public,
		Configured: d.Configured(), Text: consentText,
		Listed: link.Listed, ListedAt: link.ListedAt, ListingText: listingText, Share: link.Share,
	}, nil
}

// doganSeed returns a fresh key seed for a new link row.
func doganSeed() []byte {
	seed := make([]byte, 32)
	_, _ = rand.Read(seed)
	return seed
}

// handleDogan returns the server's Dogan status to the owner.
func (s *Server) handleDogan(w http.ResponseWriter, r *http.Request) {
	if !s.requireOwner(w, r) {
		return
	}
	info, err := s.doganInfo(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleSetDogan records the owner's decision: agree starts reporting,
// decline stops it and asks Dogan to delete everything (deleted: confirmed).
func (s *Server) handleSetDogan(w http.ResponseWriter, r *http.Request) {
	if !s.requireOwner(w, r) {
		return
	}
	var req struct {
		Agree bool `json:"agree"`
		// Text: consent text version shown.
		Text int `json:"text"`
		// PublicURL: address used by the owner's client.
		PublicURL string `json:"public_url"`
	}
	if !decode(w, r, &req) {
		return
	}
	d := s.opts.Dogan
	if d == nil {
		writeError(w, http.StatusConflict, "dogan_off")
		return
	}
	if req.Agree && req.Text != consentText {
		writeError(w, http.StatusConflict, "consent_outdated")
		return
	}
	public := strings.TrimRight(strings.TrimSpace(req.PublicURL), "/")
	if public != "" {
		u, err := url.Parse(public)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
			u.RawQuery != "" || u.Fragment != "" {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
	}
	owner := caller(r.Context()).user.ID
	deleted := false
	if req.Agree {
		if err := d.Agree(r.Context(), owner, req.Text, public); err != nil {
			internalError(w, r, err)
			return
		}
	} else {
		var err error
		deleted, err = d.Decline(r.Context(), owner, req.Text)
		if err != nil && !deleted {
			// Dogan unreachable: stopped; deletion retried in the background.
			slog.WarnContext(r.Context(), "Dogan: leaving not confirmed yet, retrying in the background", "err", err)
		}
	}
	s.audit(r, auditDoganConsent, targetName(store.AuditServer, ""), detail("agreed", req.Agree), detail("deleted", deleted))
	info, err := s.doganInfo(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		doganInfo
		Deleted bool `json:"deleted"`
	}{info, deleted})
}

// handleSetDoganListing records the owner's listing choice; requires consent.
func (s *Server) handleSetDoganListing(w http.ResponseWriter, r *http.Request) {
	if !s.requireOwner(w, r) {
		return
	}
	var req struct {
		Listed bool `json:"listed"`
		// Text: listing text version shown.
		Text int `json:"text"`
	}
	if !decode(w, r, &req) {
		return
	}
	d := s.opts.Dogan
	if d == nil {
		writeError(w, http.StatusConflict, "dogan_off")
		return
	}
	if req.Listed && req.Text != listingText {
		writeError(w, http.StatusConflict, "consent_outdated")
		return
	}
	err := d.SetListed(r.Context(), req.Listed, caller(r.Context()).user.ID, req.Text)
	if errors.Is(err, store.ErrDoganNotAgreed) {
		writeError(w, http.StatusConflict, "dogan_not_agreed")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditDoganListing, targetName(store.AuditServer, ""), detail("listed", req.Listed))
	info, err := s.doganInfo(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleSetDoganShare records which counts the owner releases.
func (s *Server) handleSetDoganShare(w http.ResponseWriter, r *http.Request) {
	if !s.requireOwner(w, r) {
		return
	}
	var req store.DoganShare
	if !decode(w, r, &req) {
		return
	}
	d := s.opts.Dogan
	if d == nil {
		writeError(w, http.StatusConflict, "dogan_off")
		return
	}
	if err := d.SetShare(r.Context(), req); err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditDoganShare, targetName(store.AuditServer, ""),
		detail("accounts", req.Accounts), detail("online", req.Online), detail("voice", req.Voice), detail("streams", req.Streams))
	info, err := s.doganInfo(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleDoganChallenge answers Dogan's registration callback
// (docs/dogan.md); no login; 404 outside a registration.
func (s *Server) handleDoganChallenge(w http.ResponseWriter, r *http.Request) {
	if s.opts.Dogan == nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	sig, ok := s.opts.Dogan.Challenge(r.URL.Query().Get("nonce"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Signature []byte `json:"signature"`
	}{sig})
}
