// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lasse-tech/palaver/server/internal/attach"
	"github.com/lasse-tech/palaver/server/internal/avatar"
	"github.com/lasse-tech/palaver/server/internal/logbuf"
	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/sound"
	"github.com/lasse-tech/palaver/server/internal/store"
)

// limits are the enforced rules, for the server details view.
type limits struct {
	UsernameMin       int `json:"username_min"`
	UsernameMax       int `json:"username_max"`
	DisplayNameMax    int `json:"display_name_max"`
	StatusTextMax     int `json:"status_text_max"`
	PasswordMin       int `json:"password_min"`
	PasswordMax       int `json:"password_max"`
	ChannelNameMax    int `json:"channel_name_max"`
	InviteMaxUses     int `json:"invite_max_uses"`
	InviteMaxHours    int `json:"invite_max_hours"`
	SessionDays       int `json:"session_days"`
	PictureMaxBytes   int `json:"picture_max_bytes"`
	PictureMinSide    int `json:"picture_min_side"`
	PictureMaxSide    int `json:"picture_max_side"`
	PictureStoredSide int `json:"picture_stored_side"`
	IconMaxSide       int `json:"icon_max_side"`
	ServerNameMax     int `json:"server_name_max"`
	ServerSubtitleMax int `json:"server_subtitle_max"`
	SoundMaxBytes     int `json:"sound_max_bytes"`
	SoundMaxMillis    int `json:"sound_max_ms"`
	FileMaxBytes      int `json:"file_max_bytes"`
	FilesPerMessage   int `json:"files_per_message"`
}

var serverLimits = limits{
	UsernameMin:       minUsernameLen,
	UsernameMax:       maxUsernameLen,
	DisplayNameMax:    maxDisplayNameLen,
	StatusTextMax:     maxStatusTextLen,
	PasswordMin:       minPasswordLen,
	PasswordMax:       maxPasswordLen,
	ChannelNameMax:    maxChannelNameLen,
	InviteMaxUses:     maxInviteUses,
	InviteMaxHours:    int(maxInviteLifetime / time.Hour),
	SessionDays:       int(SessionLifetime / (24 * time.Hour)),
	PictureMaxBytes:   avatar.MaxBytes,
	PictureMinSide:    avatar.MinSide,
	PictureMaxSide:    avatar.MaxSide,
	PictureStoredSide: avatar.Size,
	IconMaxSide:       avatar.IconMaxSide,
	ServerNameMax:     maxServerNameLen,
	ServerSubtitleMax: maxServerSubtitleLen,
	SoundMaxBytes:     sound.MaxBytes,
	SoundMaxMillis:    sound.MaxMillis,
	FileMaxBytes:      attach.MaxBytes,
	FilesPerMessage:   attach.MaxFiles,
}

// serverInfo is GET /api/server: name, picture, clock and rules for every
// signed-in account; versions and LiveKit address for admitted members
// (memberInfo); start time and figures for admins (adminInfo, Stats).
type serverInfo struct {
	Name string `json:"name"`
	// Subtitle: line under the name, e.g. the branch of an organisation;
	// empty: none.
	Subtitle string `json:"subtitle"`
	// Header: sidebar head template (store.HeaderTemplates).
	Header     string    `json:"header"`
	ServerTime time.Time `json:"server_time"`
	OpenReg    bool      `json:"open_registration"`
	Limits     limits    `json:"limits"`
	// Stats: store.ServerStats for admins, else only the icon version.
	Stats any `json:"stats"`
	*memberInfo
	*adminInfo
}

type memberInfo struct {
	// AFK: AFK channel and idle minutes (store.AFK), plus voiceTimeout.
	AFK              store.AFK `json:"afk"`
	VoiceTimeoutMins int       `json:"voice_timeout_minutes"`
	Version          string    `json:"version"`
	GoVersion        string    `json:"go_version"`
	OS               string    `json:"os"`
	Arch             string    `json:"arch"`
	LiveKitURL       string    `json:"livekit_url"`
}

type adminInfo struct {
	StartedAt time.Time `json:"started_at"`
}

// handleServerInfo reports server details visible to the caller (serverInfo).
func (s *Server) handleServerInfo(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.Stats(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	name, err := s.store.ServerName(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	subtitle, err := s.store.ServerSubtitle(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	header, err := s.store.HeaderTemplate(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	p := caller(r.Context())
	info := serverInfo{
		Name:       name,
		Subtitle:   subtitle,
		Header:     header,
		ServerTime: time.Now(),
		OpenReg:    s.opts.OpenRegistration,
		Limits:     serverLimits,
		Stats: struct {
			IconVersion *int64 `json:"icon_version"`
		}{stats.IconVersion},
	}
	if !p.user.Pending {
		afk, err := s.store.AFK(r.Context())
		if err != nil {
			internalError(w, r, err)
			return
		}
		info.memberInfo = &memberInfo{
			AFK:              afk,
			VoiceTimeoutMins: int(voiceTimeout / time.Minute),
			Version:          s.opts.Version,
			GoVersion:        runtime.Version(),
			OS:               runtime.GOOS,
			Arch:             runtime.GOARCH,
			LiveKitURL:       s.voice.URL(),
		}
	}
	if p.perms.Has(perm.Admin) {
		info.adminInfo = &adminInfo{StartedAt: s.startedAt}
		info.Stats = stats
	}
	writeJSON(w, http.StatusOK, info)
}

// AFK limits.
const (
	minAFKMinutes = 15
	maxAFKMinutes = 60
)

// handleSetAFK sets the AFK voice channel (null: none) and the idle minutes
// before the desktop app moves members there.
func (s *Server) handleSetAFK(w http.ResponseWriter, r *http.Request) {
	var req store.AFK
	if !decode(w, r, &req) {
		return
	}
	if req.Minutes < minAFKMinutes || req.Minutes > maxAFKMinutes {
		writeError(w, http.StatusBadRequest, "invalid_afk_minutes")
		return
	}
	channelName := ""
	if req.ChannelID != nil {
		c, err := s.store.Channel(r.Context(), *req.ChannelID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && (c.Kind != store.KindVoice || c.Direct)) {
			writeError(w, http.StatusBadRequest, "invalid_afk_channel")
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		channelName = c.Name
	}
	if err := s.store.SetAFK(r.Context(), req); err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditAFKChanged, targetName(store.AuditServer, ""),
		detail("channel", channelName), detail("minutes", req.Minutes))
	s.events.Publish(Event{Type: EventServer}, everyone)
	// AFK channel permissions differ (voiceRights).
	s.events.Publish(Event{Type: EventChannels}, admitted)
	s.refreshVoice(r.Context())
	writeJSON(w, http.StatusOK, req)
}

// handleSetHeader sets the sidebar head template (store.HeaderTemplates).
func (s *Server) handleSetHeader(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Template string `json:"template"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !slices.Contains(store.HeaderTemplates, req.Template) {
		writeError(w, http.StatusBadRequest, "invalid_header_template")
		return
	}
	old, err := s.store.HeaderTemplate(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := s.store.SetHeaderTemplate(r.Context(), req.Template); err != nil {
		internalError(w, r, err)
		return
	}
	if req.Template != old {
		s.audit(r, auditHeaderChanged, targetName(store.AuditServer, ""), detail("template", change(old, req.Template)))
	}
	s.events.Publish(Event{Type: EventServer}, everyone)
	writeJSON(w, http.StatusOK, req)
}

// Bounds of the server name and subtitle.
const (
	maxServerNameLen     = 64
	maxServerSubtitleLen = 64
)

// ServerName trims a server name and reports whether it fits (1 to 64
// characters); for PATCH /api/server and palaverd profile.
func ServerName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	return name, n > 0 && n <= maxServerNameLen && plainLine(name)
}

// ServerSubtitle trims a server subtitle and reports whether it fits (0 to 64
// characters; empty: none); for PATCH /api/server and palaverd profile.
func ServerSubtitle(subtitle string) (string, bool) {
	subtitle = strings.TrimSpace(subtitle)
	return subtitle, utf8.RuneCountInString(subtitle) <= maxServerSubtitleLen && plainLine(subtitle)
}

// handleUpdateServer changes the server's name and/or subtitle; an absent
// field stays as it is. Without either, the name is missing
// (invalid_server_name).
func (s *Server) handleUpdateServer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     *string `json:"name"`
		Subtitle *string `json:"subtitle"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Name == nil && req.Subtitle == nil {
		writeError(w, http.StatusBadRequest, "invalid_server_name")
		return
	}
	var name, subtitle string
	if req.Name != nil {
		var ok bool
		if name, ok = ServerName(*req.Name); !ok {
			writeError(w, http.StatusBadRequest, "invalid_server_name")
			return
		}
	}
	if req.Subtitle != nil {
		var ok bool
		if subtitle, ok = ServerSubtitle(*req.Subtitle); !ok {
			writeError(w, http.StatusBadRequest, "invalid_server_subtitle")
			return
		}
	}
	oldName, err := s.store.ServerName(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	oldSubtitle, err := s.store.ServerSubtitle(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	if req.Name == nil {
		name = oldName
	} else if err := s.store.SetServerName(r.Context(), name); err != nil {
		internalError(w, r, err)
		return
	}
	if req.Subtitle == nil {
		subtitle = oldSubtitle
	} else if err := s.store.SetServerSubtitle(r.Context(), subtitle); err != nil {
		internalError(w, r, err)
		return
	}
	if name != oldName {
		s.audit(r, auditServerRenamed, targetName(store.AuditServer, name), detail("name", change(oldName, name)))
	}
	if subtitle != oldSubtitle {
		s.audit(r, auditServerSubtitle, targetName(store.AuditServer, name), detail("subtitle", change(oldSubtitle, subtitle)))
	}
	s.events.Publish(Event{Type: EventServer}, everyone)
	writeJSON(w, http.StatusOK, struct {
		Name     string `json:"name"`
		Subtitle string `json:"subtitle"`
	}{name, subtitle})
}

// handleSetServerIcon stores a new server picture and returns its version.
func (s *Server) handleSetServerIcon(w http.ResponseWriter, r *http.Request) {
	img, ok := s.readPicture(w, r, avatar.NormalizeIcon)
	if !ok {
		return
	}
	version, err := s.store.SetServerIcon(r.Context(), img)
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditServerIconSet, detail("size", len(img)))
	s.events.Publish(Event{Type: EventServer}, everyone)
	writeJSON(w, http.StatusOK, struct {
		IconVersion *int64 `json:"icon_version"`
	}{&version})
}

// handleDeleteServerIcon removes the server picture.
func (s *Server) handleDeleteServerIcon(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteServerIcon(r.Context()); err != nil {
		internalError(w, r, err)
		return
	}
	s.audit(r, auditServerIconRemoved)
	s.events.Publish(Event{Type: EventServer}, everyone)
	writeJSON(w, http.StatusOK, struct {
		IconVersion *int64 `json:"icon_version"`
	}{nil})
}

// handleServerIcon serves the server picture as PNG.
func (s *Server) handleServerIcon(w http.ResponseWriter, r *http.Request) {
	img, version, err := s.store.ServerIcon(r.Context())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writePicture(w, img, version)
}

// handleServerLog returns the newest in-memory log records, newest first;
// ?level=warn or error filters lesser ones.
func (s *Server) handleServerLog(w http.ResponseWriter, r *http.Request) {
	level := slog.LevelInfo
	if q := r.URL.Query().Get("level"); q != "" {
		if err := level.UnmarshalText([]byte(q)); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request")
			return
		}
	}
	entries := []logbuf.Entry{}
	if s.opts.Log != nil {
		entries = s.opts.Log.Entries(level)
	}
	writeJSON(w, http.StatusOK, struct {
		Capacity int            `json:"capacity"`
		Entries  []logbuf.Entry `json:"entries"`
	}{s.opts.Log.Capacity(), entries})
}
