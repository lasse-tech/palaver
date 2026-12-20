// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package dogan

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// Run follows the owner's decision until ctx ends, restarting on each change.
func (c *Client) Run(ctx context.Context) {
	for {
		work, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			c.cycle(work)
		}()
		select {
		case <-ctx.Done():
			cancel()
			<-done
			return
		case <-c.wake:
			cancel()
			<-done
		}
	}
}

// cycle acts on the current decision until ctx ends.
func (c *Client) cycle(ctx context.Context) {
	link, err := c.store.DoganLink(ctx, newSeed())
	if err != nil {
		if ctx.Err() == nil {
			slog.ErrorContext(ctx, "Dogan: cannot read the link, not reporting", "err", err)
		}
		return
	}
	if link.LeavePending {
		c.setState(StateLeaving)
		if !retry(ctx, "leaving", func() (bool, error) { return c.leave(ctx) }) {
			return
		}
		if link, err = c.store.DoganLink(ctx, newSeed()); err != nil {
			return
		}
	}
	// New enrollment code: consent unless the owner declined.
	newCode := c.cfg.EnrollCode != "" && !bytes.Equal(codeHash(c.cfg.EnrollCode), link.CodeHash)
	if link.Consent == "" && newCode {
		if err := c.store.SetDoganConsent(ctx, true, nil, 0, ""); err != nil {
			slog.ErrorContext(ctx, "Dogan: cannot save the consent from palaverd.env", "err", err)
			return
		}
		link.Consent = store.DoganAgreed
	}
	switch link.Consent {
	case "":
		c.setState(StateUndecided)
		<-ctx.Done()
		return
	case store.DoganDeclined:
		c.setState(StateDeclined)
		<-ctx.Done()
		return
	}
	publicURL := c.cfg.PublicURL
	if publicURL == "" {
		publicURL = link.PublicURL
	}
	if publicURL == "" {
		c.setState(StateNoAddress)
		slog.WarnContext(ctx, "Dogan: the owner agreed, but this server's public address is unknown; set PALAVER_PUBLIC_URL")
		<-ctx.Done()
		return
	}
	key := ed25519.NewKeyFromSeed(link.Seed)
	c.mu.Lock()
	c.key, c.publicURL = key, publicURL
	c.mu.Unlock()

	interval := time.Minute
	if link.ServerID == "" || link.URL != c.cfg.URL || newCode {
		c.setState(StateJoining)
		var id string
		var every time.Duration
		var ok bool
		if newCode {
			id, every, ok = c.enroll(ctx, key, publicURL)
		} else {
			id, every, ok = c.register(ctx, key, publicURL)
		}
		if !ok {
			c.setState(StateFailing)
			<-ctx.Done()
			return
		}
		link.ServerID = id
		if every > 0 {
			interval = every
		}
	}
	if c.report(ctx, key, link.ServerID, publicURL, link.Listed, link.Share, interval) {
		// Unknown at Dogan: unlink, restart after a minute.
		if err := c.store.DoganForgotten(ctx); err != nil {
			slog.ErrorContext(ctx, "Dogan: cannot save the unlink", "err", err)
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Minute):
			c.restart()
		}
	}
}

// retry calls try with growing backoff until done or ctx ends; what labels the log.
func retry(ctx context.Context, what string, try func() (done bool, err error)) bool {
	wait := 10 * time.Second
	for {
		done, err := try()
		if done {
			return err == nil
		}
		slog.WarnContext(ctx, "Dogan: "+what+" failed, retrying", "err", err, "in", wait)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(wait):
		}
		wait = min(2*wait, 10*time.Minute)
	}
}

// report sends heartbeats every interval (Dogan may change it); true if Dogan no longer knows the server.
func (c *Client) report(ctx context.Context, key ed25519.PrivateKey, serverID, publicURL string, listed bool, share store.DoganShare, interval time.Duration) bool {
	var seq, last int64
	var lastUpload string
	var uploadedAt time.Time
	for {
		seq++
		hb := c.cfg.Collect(ctx)
		hb.Seq = seq
		hb.Server.BaseURL = publicURL
		hb.Server.WebURL = c.cfg.WebURL
		hb.Server.Listed = &listed
		withhold(&hb, share)
		icon := ""
		if hb.Icon != nil {
			sum := sha256.Sum256(hb.Icon)
			icon = hex.EncodeToString(sum[:])
		}
		hb.Server.Icon = &icon
		// Strictly increasing timestamps.
		ts := max(time.Now().Unix(), last+1)
		last = ts
		every, held, err := c.beat(ctx, key, serverID, ts, hb)
		// One upload per icon and hour: Dogan that keeps holding another one gets no stream of uploads.
		if err == nil && icon != "" && held != icon && (icon != lastUpload || time.Since(uploadedAt) > time.Hour) {
			lastUpload, uploadedAt = icon, time.Now()
			ts = max(time.Now().Unix(), last+1)
			last = ts
			if err := c.uploadIcon(ctx, key, serverID, ts, hb.Icon); err != nil {
				slog.WarnContext(ctx, "Dogan: icon not uploaded", "err", err)
			}
		}
		switch {
		case ctx.Err() != nil:
			return false
		case isCode(err, "unknown_server"):
			slog.WarnContext(ctx, "Dogan: this server is unknown there (removed?)", "server_id", serverID)
			c.setState(StateFailing)
			return true
		case err != nil:
			c.noteFailure(ctx, err)
		default:
			c.noteFailure(ctx, nil)
			if every > 0 {
				interval = every
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(interval):
		}
	}
}

// beat sends a heartbeat; returns Dogan's interval and the SHA-256 of the icon it holds.
func (c *Client) beat(ctx context.Context, key ed25519.PrivateKey, serverID string, ts int64, hb Heartbeat) (time.Duration, string, error) {
	body, err := json.Marshal(hb)
	if err != nil {
		return 0, "", fmt.Errorf("encode heartbeat: %w", err)
	}
	var resp struct {
		Interval int    `json:"interval"`
		Icon     string `json:"icon"`
	}
	err = c.post(ctx, "/api/v1/heartbeat", body, signedHeader(key, serverID, signingMessage(serverID, ts, body), ts), &resp)
	return remoteInterval(resp.Interval), resp.Icon, err
}

// Bounds of the heartbeat interval Dogan may set.
const (
	minInterval = time.Minute
	maxInterval = time.Hour
)

// remoteInterval turns Dogan's interval in seconds into a duration within
// [minInterval, maxInterval], bounded before the conversion can overflow.
func remoteInterval(seconds int) time.Duration {
	return time.Duration(min(max(seconds, int(minInterval/time.Second)), int(maxInterval/time.Second))) * time.Second
}

// uploadIcon sends the server icon (PNG) to Dogan.
func (c *Client) uploadIcon(ctx context.Context, key ed25519.PrivateKey, serverID string, ts int64, png []byte) error {
	header := signedHeader(key, serverID, iconMessage(serverID, ts, png), ts)
	header["Content-Type"] = "image/png"
	var resp struct {
		Icon string `json:"icon"`
	}
	return c.post(ctx, "/api/v1/icon", png, header, &resp)
}

// noteFailure sets the state and logs once per change between failing and reporting.
func (c *Client) noteFailure(ctx context.Context, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case err != nil:
		c.state = StateFailing
		if !c.failing {
			c.failing = true
			slog.WarnContext(ctx, "Dogan: heartbeat failed", "err", err)
		}
	default:
		c.state = StateReporting
		if c.failing {
			c.failing = false
			slog.InfoContext(ctx, "Dogan: heartbeats get through again")
		}
	}
}
