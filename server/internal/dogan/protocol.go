// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package dogan

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strconv"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// Signed message labels. Never change: Dogan checks them.
const (
	signingLabel    = "dogan/heartbeat/v1"
	registerLabel   = "dogan/register/v1"
	deregisterLabel = "dogan/deregister/v1"
	iconLabel       = "dogan/icon/v1"
)

// signingMessage is the signed message of a heartbeat with body.
func signingMessage(serverID string, timestamp int64, body []byte) []byte {
	return labeled(signingLabel, serverID, timestamp, body)
}

// deregisterMessage is the signed message of a deregistration.
func deregisterMessage(serverID string, timestamp int64, body []byte) []byte {
	return labeled(deregisterLabel, serverID, timestamp, body)
}

// iconMessage is the signed message of an icon upload (body: the PNG).
func iconMessage(serverID string, timestamp int64, body []byte) []byte {
	return labeled(iconLabel, serverID, timestamp, body)
}

func labeled(label, serverID string, timestamp int64, body []byte) []byte {
	sum := sha256.Sum256(body)
	return []byte(label + "\n" + serverID + "\n" + strconv.FormatInt(timestamp, 10) + "\n" + hex.EncodeToString(sum[:]))
}

// registerMessage is the signed answer to Dogan's registration nonce.
func registerMessage(nonce, baseURL string, publicKey []byte) []byte {
	return []byte(registerLabel + "\n" + nonce + "\n" + baseURL + "\n" + hex.EncodeToString(publicKey))
}

func signedHeader(key ed25519.PrivateKey, serverID string, msg []byte, ts int64) map[string]string {
	return map[string]string{
		"Dogan-Server":    serverID,
		"Dogan-Timestamp": strconv.FormatInt(ts, 10),
		"Dogan-Signature": base64.StdEncoding.EncodeToString(ed25519.Sign(key, msg)),
	}
}

// Heartbeat is the body of a heartbeat. Everything but Seq is optional.
type Heartbeat struct {
	Seq    int64      `json:"seq"`
	Server ServerInfo `json:"server"`
	Usage  Usage      `json:"usage"`
	Health Health     `json:"health"`
	// Icon: PNG, nil without one; not sent, uploaded separately when Dogan holds another.
	Icon []byte `json:"-"`
}

// ServerInfo describes the server and what it runs.
type ServerInfo struct {
	Name    string `json:"name,omitempty"`
	BaseURL string `json:"base_url,omitempty"`
	// WebURL: web client address if not BaseURL (PALAVER_WEB_URL).
	WebURL           string `json:"web_url,omitempty"`
	Version          string `json:"version,omitempty"`
	StartedAt        string `json:"started_at,omitempty"`
	OpenRegistration *bool  `json:"open_registration,omitempty"`
	// Listed: owner agreed to Dogan's public list of outposts.
	Listed *bool `json:"listed,omitempty"`
	// Icon: SHA-256 (hex) of the server icon; "" without one.
	Icon       *string `json:"icon,omitempty"`
	LiveKitURL string  `json:"livekit_url,omitempty"`
	Go         string  `json:"go,omitempty"`
	OS         string  `json:"os,omitempty"`
	Arch       string  `json:"arch,omitempty"`
}

// Usage holds counts only.
type Usage struct {
	Accounts            *int64 `json:"accounts,omitempty"`
	AccountsPending     *int64 `json:"accounts_pending,omitempty"`
	Online              *int64 `json:"online,omitempty"`
	InVoice             *int64 `json:"in_voice,omitempty"`
	VoiceChannelsActive *int64 `json:"voice_channels_active,omitempty"`
	VoiceChannels       *int64 `json:"voice_channels,omitempty"`
	ScreenShares        *int64 `json:"screen_shares,omitempty"`
	Messages24h         *int64 `json:"messages_24h,omitempty"`
	AttachmentsBytes    *int64 `json:"attachments_bytes,omitempty"`
	// Withheld: groups not released by the owner; their counts are absent, not zero.
	Withheld []string `json:"withheld,omitempty"`
}

// The names in Usage.Withheld.
const (
	WithheldAccounts = "accounts" // accounts, accounts_pending
	WithheldOnline   = "online"   // online
	WithheldVoice    = "voice"    // in_voice, voice_channels_active, livekit_rooms
	WithheldStreams  = "streams"  // screen_shares
)

// withhold drops the counts the owner did not release.
func withhold(hb *Heartbeat, share store.DoganShare) {
	u := &hb.Usage
	if !share.Accounts {
		u.Accounts, u.AccountsPending = nil, nil
		u.Withheld = append(u.Withheld, WithheldAccounts)
	}
	if !share.Online {
		u.Online = nil
		u.Withheld = append(u.Withheld, WithheldOnline)
	}
	if !share.Voice {
		u.InVoice, u.VoiceChannelsActive, hb.Health.LiveKitRooms = nil, nil, nil
		u.Withheld = append(u.Withheld, WithheldVoice)
	}
	if !share.Streams {
		u.ScreenShares = nil
		u.Withheld = append(u.Withheld, WithheldStreams)
	}
}

// Health is the server's own view of its health.
type Health struct {
	DBLatencyMs      *float64 `json:"db_latency_ms,omitempty"`
	DBSizeBytes      *int64   `json:"db_size_bytes,omitempty"`
	SchemaVersion    *int64   `json:"schema_version,omitempty"`
	LiveKitOK        *bool    `json:"livekit_ok,omitempty"`
	LiveKitRooms     *int64   `json:"livekit_rooms,omitempty"`
	Requests5m       *int64   `json:"requests_5m,omitempty"`
	Errors5xx5m      *int64   `json:"errors_5xx_5m,omitempty"`
	EventConnections *int64   `json:"event_connections,omitempty"`
}

// joined is Dogan's answer to an enrollment or registration.
type joined struct {
	ServerID string `json:"server_id"`
	Interval int    `json:"interval"`
}
