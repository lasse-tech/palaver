// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package dogan reports this server to Dogan (docs/dogan.md): after the
// owner's consent or an enrollment code it registers and sends a signed
// heartbeat with counts and health every minute; switching off deregisters.
// Own copy of protocol v1, no imports from Dogan.
package dogan

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// DefaultURL is the Dogan used unless PALAVER_DOGAN_URL is set.
const DefaultURL = "https://www.lasse-tech.de/dogan"

// Config configures the client.
type Config struct {
	// URL is Dogan's base URL (PALAVER_DOGAN_URL, default DefaultURL).
	URL string
	// EnrollCode is a one-time code from Dogan (PALAVER_DOGAN_ENROLL); counts as consent.
	EnrollCode string
	// PublicURL is this server's public address (PALAVER_PUBLIC_URL); fallback: the owner's client address.
	PublicURL string
	// WebURL is the web client address if not PublicURL (PALAVER_WEB_URL).
	WebURL string
	// Version goes into the User-Agent.
	Version string
	// Collect gathers a heartbeat; Seq and BaseURL are filled in here.
	Collect func(context.Context) Heartbeat
}

// State is what the client is doing.
type State string

// The states of the client.
const (
	StateUndecided State = "undecided"  // owner has not answered
	StateDeclined  State = "declined"   // owner said no or switched off
	StateNoAddress State = "no_address" // agreed, public address unknown
	StateJoining   State = "joining"    // enrolling or registering
	StateReporting State = "reporting"  // heartbeats get through
	StateFailing   State = "failing"    // agreed, Dogan unreachable or refusing
	StateLeaving   State = "leaving"    // switched off, deletion unconfirmed
)

// Client reports to Dogan.
type Client struct {
	cfg   Config
	store *store.Store
	http  *http.Client
	// wake restarts the work after a decision change.
	wake chan struct{}
	// leaving serializes leave.
	leaving sync.Mutex

	mu    sync.Mutex
	state State
	// failing: last request failed.
	failing bool
	// registering: Challenge answers with key.
	registering bool
	key         ed25519.PrivateKey
	// publicURL is the address in use.
	publicURL string
}

// New returns a client; Run does the work.
func New(cfg Config, st *store.Store) *Client {
	cfg.URL = strings.TrimRight(cfg.URL, "/")
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	return &Client{cfg: cfg, store: st, http: &http.Client{Timeout: 15 * time.Second}, wake: make(chan struct{}, 1),
		state: StateUndecided}
}

// SetCollect sets the heartbeat collector; call before Run.
func (c *Client) SetCollect(collect func(context.Context) Heartbeat) { c.cfg.Collect = collect }

// PublicURL is PALAVER_PUBLIC_URL; empty if unset.
func (c *Client) PublicURL() string { return c.cfg.PublicURL }

// URL is the Dogan this server reports to.
func (c *Client) URL() string { return c.cfg.URL }

// Configured reports whether PALAVER_DOGAN_ENROLL is set.
func (c *Client) Configured() bool { return c.cfg.EnrollCode != "" }

// State returns the current state.
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *Client) setState(s State) {
	c.mu.Lock()
	c.state = s
	c.mu.Unlock()
}

// SetListed stores the owner's listing choice (text: listing text version) and sends a heartbeat at once.
func (c *Client) SetListed(ctx context.Context, listed bool, owner int64, text int) error {
	if err := c.link(ctx); err != nil {
		return err
	}
	if err := c.store.SetDoganListed(ctx, listed, owner, text); err != nil {
		return err
	}
	c.restart()
	return nil
}

// SetShare stores which counts the owner releases and sends a heartbeat at once.
func (c *Client) SetShare(ctx context.Context, share store.DoganShare) error {
	if err := c.link(ctx); err != nil {
		return err
	}
	if err := c.store.SetDoganShare(ctx, share); err != nil {
		return err
	}
	c.restart()
	return nil
}

// Agree stores the owner's consent (text: consent text version; publicURL: the client's address) and starts reporting.
func (c *Client) Agree(ctx context.Context, owner int64, text int, publicURL string) error {
	if err := c.link(ctx); err != nil {
		return err
	}
	if err := c.store.SetDoganConsent(ctx, true, &owner, text, strings.TrimRight(publicURL, "/")); err != nil {
		return err
	}
	c.restart()
	return nil
}

// Decline stores the owner's no, stops reporting and deregisters. deleted:
// Dogan confirmed deletion; false: unreachable, retried in the background.
func (c *Client) Decline(ctx context.Context, owner int64, text int) (deleted bool, err error) {
	if err := c.link(ctx); err != nil {
		return false, err
	}
	if err := c.store.SetDoganConsent(ctx, false, &owner, text, ""); err != nil {
		return false, err
	}
	c.restart()
	leaveCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return c.leave(leaveCtx)
}

// link creates the link row if missing.
func (c *Client) link(ctx context.Context) error {
	_, err := c.store.DoganLink(ctx, newSeed())
	return err
}

func (c *Client) restart() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Challenge signs Dogan's registration nonce; false outside a registration.
func (c *Client) Challenge(nonce string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.registering || c.key == nil || c.publicURL == "" || nonce == "" || len(nonce) > 128 {
		return nil, false
	}
	return ed25519.Sign(c.key, registerMessage(nonce, c.publicURL, c.key.Public().(ed25519.PublicKey))), true
}
