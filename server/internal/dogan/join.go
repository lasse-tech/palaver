// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package dogan

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
)

// codeHash hashes an enrollment code as typed.
func codeHash(code string) []byte {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return sum[:]
}

func newSeed() []byte {
	seed := make([]byte, ed25519.SeedSize)
	_, _ = rand.Read(seed) // never fails (crypto/rand)
	return seed
}

// enroll trades the enrollment code for a server ID, retrying; false if it cannot succeed or ctx ended.
func (c *Client) enroll(ctx context.Context, key ed25519.PrivateKey, publicURL string) (string, time.Duration, bool) {
	body, err := json.Marshal(struct {
		Code      string `json:"code"`
		PublicKey []byte `json:"public_key"`
		BaseURL   string `json:"base_url"`
	}{c.cfg.EnrollCode, key.Public().(ed25519.PublicKey), publicURL})
	if err != nil {
		slog.ErrorContext(ctx, "Dogan: encode enrollment", "err", err)
		return "", 0, false
	}
	var resp joined
	ok := retry(ctx, "enrollment", func() (bool, error) {
		c.setState(StateJoining)
		err := c.post(ctx, "/api/v1/enroll", body, nil, &resp)
		if err != nil {
			c.setState(StateFailing)
		}
		var apiErr *apiError
		switch {
		case err == nil && !validServerID(resp.ServerID):
			slog.ErrorContext(ctx, "Dogan: enrollment answered with an invalid server id")
			return false, errInvalidServerID
		case err == nil:
			if err := c.store.SetDoganEnrollment(ctx, c.cfg.URL, resp.ServerID, codeHash(c.cfg.EnrollCode)); err != nil {
				slog.ErrorContext(ctx, "Dogan: enrolled, but cannot save it", "err", err)
				return true, err
			}
			slog.InfoContext(ctx, "Dogan: enrolled", "dogan", c.cfg.URL, "server_id", resp.ServerID)
			return true, nil
		case errors.As(err, &apiErr) && apiErr.permanent():
			// enroll_invalid, enroll_expired, enroll_used
			slog.ErrorContext(ctx, "Dogan: enrollment refused, create a new code in Dogan", "code", apiErr.code)
			return true, err
		}
		return false, err
	})
	return resp.ServerID, remoteInterval(resp.Interval), ok
}

// errInvalidServerID: Dogan named this server in a way palaverd will not store or sign.
var errInvalidServerID = errors.New("invalid server id from Dogan")

// validServerID: a short opaque token (letters, digits, "-"), as it goes into
// signed messages and the Dogan-Server header.
func validServerID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	return strings.Trim(id, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") == ""
}

// register joins without a code; Dogan calls back (Challenge) during the request.
func (c *Client) register(ctx context.Context, key ed25519.PrivateKey, publicURL string) (string, time.Duration, bool) {
	name := ""
	if c.cfg.Collect != nil {
		name = c.cfg.Collect(ctx).Server.Name
	}
	body, err := json.Marshal(struct {
		PublicKey []byte `json:"public_key"`
		BaseURL   string `json:"base_url"`
		Name      string `json:"name"`
	}{key.Public().(ed25519.PublicKey), publicURL, name})
	if err != nil {
		slog.ErrorContext(ctx, "Dogan: encode registration", "err", err)
		return "", 0, false
	}
	var resp joined
	c.mu.Lock()
	c.registering = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.registering = false
		c.mu.Unlock()
	}()
	// Retries refusals too.
	ok := retry(ctx, "registration", func() (bool, error) {
		c.setState(StateJoining)
		err := c.post(ctx, "/api/v1/register", body, nil, &resp)
		if err != nil {
			c.setState(StateFailing)
			return false, err
		}
		if !validServerID(resp.ServerID) {
			c.setState(StateFailing)
			slog.ErrorContext(ctx, "Dogan: registration answered with an invalid server id")
			return false, errInvalidServerID
		}
		if err := c.store.SetDoganRegistration(ctx, c.cfg.URL, resp.ServerID); err != nil {
			slog.ErrorContext(ctx, "Dogan: registered, but cannot save it", "err", err)
			return true, err
		}
		slog.InfoContext(ctx, "Dogan: registered", "dogan", c.cfg.URL, "server_id", resp.ServerID)
		return true, nil
	})
	return resp.ServerID, remoteInterval(resp.Interval), ok
}

// leave deregisters if a leave is pending; true once nothing is left at Dogan.
func (c *Client) leave(ctx context.Context) (bool, error) {
	c.leaving.Lock()
	defer c.leaving.Unlock()
	link, err := c.store.DoganLink(ctx, newSeed())
	if err != nil {
		return false, err
	}
	if !link.LeavePending {
		return true, nil
	}
	if link.ServerID != "" && link.URL != "" {
		key := ed25519.NewKeyFromSeed(link.Seed)
		body := []byte("{}")
		ts := time.Now().Unix()
		var resp struct {
			Deleted bool `json:"deleted"`
		}
		err := c.postTo(ctx, link.URL, "/api/v1/deregister", body, signedHeader(key, link.ServerID, deregisterMessage(link.ServerID, ts, body), ts), &resp)
		if isCode(err, "unknown_server") {
			slog.InfoContext(ctx, "Dogan: did not know this server any more, nothing to delete there")
		} else if err != nil {
			return false, err
		}
	}
	if err := c.store.DoganLeft(ctx, newSeed()); err != nil {
		return false, err
	}
	slog.InfoContext(ctx, "Dogan: left, Dogan deleted everything about this server")
	c.setState(StateDeclined)
	return true, nil
}
