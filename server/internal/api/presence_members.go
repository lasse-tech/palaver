// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"log/slog"
	"net/http"

	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/voice"
)

// member is a user in the member list. Username: only for admins and the
// account itself.
type member struct {
	ID            int64  `json:"id"`
	Username      string `json:"username,omitempty"`
	DisplayName   string `json:"display_name"`
	AvatarVersion *int64 `json:"avatar_version"`
	Status        string `json:"status"`
	// StatusText: own status line; empty: none.
	StatusText string  `json:"status_text"`
	RoleIDs    []int64 `json:"role_ids"`
	// Bot: bot account.
	Bot bool `json:"bot"`
	// Title: given by an admin, else the highest role shown as a title; empty: none.
	Title string `json:"title,omitempty"`
	// TitleFromRole: Title is a role's name, none given.
	TitleFromRole bool `json:"title_from_role,omitempty"`
	// TitleHidden: the member hides the title; shown only where it is edited.
	TitleHidden bool `json:"title_hidden,omitempty"`
	// Activity: game being played; empty: none.
	Activity string `json:"activity,omitempty"`
	// Voice: the member's voice channel; nil: none or not visible to the viewer.
	Voice *memberVoice `json:"voice"`
}

// voiceOf is a participant's voice state in a channel.
func (s *Server) voiceOf(channelID int64, vp voice.Participant) memberVoice {
	return memberVoice{
		ChannelID: channelID, Muted: vp.Muted, Sharing: vp.Sharing, Camera: vp.Camera, ServerMuted: s.mutes.has(channelID, vp.Who),
	}
}

type memberVoice struct {
	ChannelID int64 `json:"channel_id"`
	Muted     bool  `json:"muted"`
	Sharing   bool  `json:"sharing"`
	// Camera: the camera is on.
	Camera bool `json:"camera"`
	// ServerMuted: microphone turned off by a moderator.
	ServerMuted bool `json:"server_muted"`
}

// handleMembers lists all admitted accounts with status, roles and visible
// voice channel; without LiveKit, no voice channels.
func (s *Server) handleMembers(w http.ResponseWriter, r *http.Request) {
	p := caller(r.Context())
	viewer := p.user.ID
	users, err := s.store.Members(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	roles, err := s.store.UserRoles(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	roleTitles, err := s.store.RoleTitles(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	a, err := s.access(r.Context(), p)
	if err != nil {
		internalError(w, r, err)
		return
	}
	channels, err := s.store.Channels(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	visible := map[int64]bool{}
	for _, c := range channels {
		visible[c.ID] = a.canSee(c)
	}
	inVoice := map[int64]memberVoice{}
	occupancy, err := s.voice.Occupancy(r.Context())
	if err != nil {
		// Logged once by voice.Issuer.
		slog.DebugContext(r.Context(), "voice occupancy", "err", err)
	}
	for channelID, participants := range occupancy {
		if !visible[channelID] {
			continue
		}
		for _, vp := range participants {
			// Guests: GET /api/guests.
			if vp.GuestID != 0 {
				continue
			}
			inVoice[vp.UserID] = s.voiceOf(channelID, vp)
		}
	}

	seesUsernames := p.perms.Has(perm.Admin)
	out := make([]member, 0, len(users))
	for _, u := range users {
		m := member{
			ID:            u.ID,
			DisplayName:   u.DisplayName,
			StatusText:    u.StatusText,
			AvatarVersion: u.AvatarVersion,
			Status:        s.presence.status(u.ID, viewer),
			RoleIDs:       roles[u.ID],
			Bot:           u.Bot,
			Activity:      s.presence.activity(u.ID, viewer),
			Title:         u.Title,
			TitleHidden:   u.HideTitle,
		}
		if m.Title == "" {
			m.Title = roleTitles[u.ID]
			m.TitleFromRole = m.Title != ""
		}
		if seesUsernames || u.ID == viewer {
			m.Username = u.Username
		}
		if m.RoleIDs == nil {
			m.RoleIDs = []int64{}
		}
		if v, ok := inVoice[u.ID]; ok {
			m.Voice = &v
			// In voice: online unless invisible.
			if m.Status == statusOffline && !s.presence.invisible(u.ID) {
				m.Status = statusOnline
			}
		}
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, out)
}
