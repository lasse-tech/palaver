// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package voice issues LiveKit join tokens for voice channels.
package voice

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// TokenLifetime bounds how long a join token can be used to (re)connect.
const TokenLifetime = 5 * time.Minute

// Config holds the LiveKit connection settings.
type Config struct {
	// URL is the LiveKit server URL the client connects to (wss://…).
	URL string
	// APIURL is the server API URL (http(s)://…); empty: URL with ws(s) → http(s).
	APIURL    string
	APIKey    string
	APISecret string
	// RoomPrefix prefixes room names; only prefixed rooms are seen.
	// Lower case letters, digits and "-".
	RoomPrefix string
}

// Issuer creates join tokens and asks LiveKit who is in which room.
type Issuer struct {
	cfg   Config
	rooms livekit.RoomService

	mu     sync.Mutex
	cached *occupancy
	// asking is closed when the running LiveKit request returns.
	asking chan struct{}
	// forgotten: forget was called while asking.
	forgotten bool
	// down: the last request to LiveKit failed (noteReachable).
	down bool
}

// NewIssuer validates cfg and returns an Issuer.
func NewIssuer(cfg Config) (*Issuer, error) {
	if cfg.URL == "" || cfg.APIKey == "" || cfg.APISecret == "" {
		return nil, errors.New("LiveKit URL, API key and API secret are required")
	}
	if strings.Trim(cfg.RoomPrefix, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		return nil, fmt.Errorf("LiveKit room prefix %q: only a-z, 0-9 and - are allowed", cfg.RoomPrefix)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	return &Issuer{cfg: cfg, rooms: livekit.NewRoomServiceProtobufClient(apiURL(cfg), client)}, nil
}

// URL returns the LiveKit URL clients connect to.
func (i *Issuer) URL() string {
	return i.cfg.URL
}

// roomName returns the LiveKit room that belongs to a voice channel.
func (i *Issuer) roomName(channelID int64) string {
	return i.cfg.RoomPrefix + "channel-" + strconv.FormatInt(channelID, 10)
}

// channelOf is the inverse of roomName; false for other prefixes.
func (i *Issuer) channelOf(room string) (int64, bool) {
	rest, ok := strings.CutPrefix(room, i.cfg.RoomPrefix+"channel-")
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	return id, err == nil
}

// Rights is what a participant may do in a voice channel: publish per Perms
// (perm.Speak, perm.ScreenShare, perm.Camera) and receive with Hear.
type Rights struct {
	Perms perm.Set
	Hear  bool
}

// Grant translates rights into a LiveKit grant for one room; perm.Connect is checked by the caller.
func Grant(room string, r Rights) *auth.VideoGrant {
	g := &auth.VideoGrant{RoomJoin: true, Room: room}
	g.SetCanSubscribe(r.Hear)
	g.SetCanPublishData(false)

	sources := publishSources(r.Perms)
	// No sources: deny publishing explicitly.
	if len(sources) == 0 {
		g.SetCanPublish(false)
	} else {
		g.SetCanPublish(true)
		g.SetCanPublishSources(sources)
	}
	return g
}

// Publishable returns the perm.Speak, perm.ScreenShare and perm.Camera flags of perms.
func Publishable(perms perm.Set) perm.Set {
	var out perm.Set
	for _, p := range []perm.Set{perm.Speak, perm.ScreenShare, perm.Camera} {
		if perms.Has(p) {
			out |= p
		}
	}
	return out
}

// publishSources are the track sources perms allow to publish. Any audio
// source needs perm.Speak: the client chooses the source label, so screen
// share sound could carry a microphone.
func publishSources(perms perm.Set) []livekit.TrackSource {
	var sources []livekit.TrackSource
	if perms.Has(perm.Speak) {
		sources = append(sources, livekit.TrackSource_MICROPHONE)
	}
	if perms.Has(perm.ScreenShare) {
		sources = append(sources, livekit.TrackSource_SCREEN_SHARE)
		if perms.Has(perm.Speak) {
			sources = append(sources, livekit.TrackSource_SCREEN_SHARE_AUDIO)
		}
	}
	if perms.Has(perm.Camera) {
		sources = append(sources, livekit.TrackSource_CAMERA)
	}
	return sources
}

// Who is a voice participant: a member (UserID) or a guest (GuestID, #170);
// exactly one is set.
type Who struct {
	UserID  int64
	GuestID int64
}

// Member is a member's Who.
func Member(userID int64) Who { return Who{UserID: userID} }

// Guest is a guest's Who.
func Guest(guestID int64) Who { return Who{GuestID: guestID} }

// guestPrefix starts a guest's LiveKit identity, so it never parses as a user ID.
const guestPrefix = "guest-"

// Identity is the LiveKit identity: the user ID, or guestPrefix and the guest ID.
func (w Who) Identity() string {
	if w.GuestID != 0 {
		return guestPrefix + strconv.FormatInt(w.GuestID, 10)
	}
	return strconv.FormatInt(w.UserID, 10)
}

// parseIdentity is the inverse of Identity; false for anything else.
func parseIdentity(identity string) (Who, bool) {
	if rest, ok := strings.CutPrefix(identity, guestPrefix); ok {
		id, err := strconv.ParseInt(rest, 10, 64)
		return Guest(id), err == nil && id > 0
	}
	id, err := strconv.ParseInt(identity, 10, 64)
	return Member(id), err == nil && id > 0
}

// Participant attributes.
const (
	// AttrAvatar is the avatar version (empty: none).
	AttrAvatar = "avatar"
	// AttrGuest is "1" for a guest (#170).
	AttrGuest = "guest"
)

// Token returns a signed join token for a user in a voice channel; identity: user ID.
func (i *Issuer) Token(channelID int64, u store.User, r Rights) (string, error) {
	avatarVersion := ""
	if u.AvatarVersion != nil {
		avatarVersion = strconv.FormatInt(*u.AvatarVersion, 10)
	}
	return i.token(channelID, Member(u.ID), u.DisplayName, map[string]string{AttrAvatar: avatarVersion}, r)
}

// GuestToken returns a signed join token for a guest in their voice channel.
func (i *Issuer) GuestToken(g store.Guest, r Rights) (string, error) {
	return i.token(g.ChannelID, Guest(g.ID), g.DisplayName, map[string]string{AttrAvatar: "", AttrGuest: "1"}, r)
}

func (i *Issuer) token(channelID int64, who Who, name string, attrs map[string]string, r Rights) (string, error) {
	at := auth.NewAccessToken(i.cfg.APIKey, i.cfg.APISecret).
		SetIdentity(who.Identity()).
		SetName(name).
		SetAttributes(attrs).
		SetValidFor(TokenLifetime).
		SetVideoGrant(Grant(i.roomName(channelID), r))
	jwt, err := at.ToJWT()
	if err != nil {
		return "", fmt.Errorf("sign LiveKit token: %w", err)
	}
	return jwt, nil
}
