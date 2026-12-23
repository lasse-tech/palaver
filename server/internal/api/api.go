// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package api implements the app server's HTTP/JSON interface.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/lasse-tech/palaver/server/internal/auth"
	"github.com/lasse-tech/palaver/server/internal/dogan"
	"github.com/lasse-tech/palaver/server/internal/logbuf"
	"github.com/lasse-tech/palaver/server/internal/perm"
	"github.com/lasse-tech/palaver/server/internal/store"
	"github.com/lasse-tech/palaver/server/internal/voice"
)

// SessionLifetime is how long a login stays valid after its last use.
const SessionLifetime = 30 * 24 * time.Hour

// sessionRenewal: a used session's expiry moves forward at most this often (one write per session).
const sessionRenewal = 24 * time.Hour

// maxBodyBytes caps JSON request bodies (uploads excepted).
const maxBodyBytes = 64 << 10

// Options configure the API.
type Options struct {
	// Version is the build's version string.
	Version string
	// OpenRegistration allows sign-up without invite; such accounts are
	// pending.
	OpenRegistration bool
	// PrivacyURL is the privacy policy every sign-up has to accept; "": none.
	PrivacyURL string
	// ImprintURL is the server's legal notice, linked at sign-in; "": none.
	ImprintURL string
	// TrustedProxies are the peers whose X-Forwarded-For is used; nil:
	// DefaultTrustedProxies.
	TrustedProxies []netip.Prefix
	// Log holds the newest log records for admins; nil: none.
	Log *logbuf.Buffer
	// AuditDays is the audit retention; 0: DefaultAuditDays.
	AuditDays int
	// Attachments is the storage for files; 0: DefaultAttachmentsMemberMB,
	// DefaultAttachmentsServerMB.
	Attachments store.AttachmentQuota
	// Dogan is the Dogan client; nil: off.
	Dogan *dogan.Client
}

// Server serves the API.
type Server struct {
	store     *store.Store
	voice     *voice.Issuer
	mux       *http.ServeMux
	opts      Options
	startedAt time.Time
	presence  *presence
	guards    *guards
	events    *hub
	// members publishes EventMembers for changes members make themselves.
	members  *notice
	mutes    *serverMutes
	requests *requestCounter
	// pulled: members moved into a full voice channel, admitted there once (voice.go).
	pulled *pulledIn
	// rings: 1:1 calls ringing (calls.go).
	rings *rings

	// deviceLinks are the open QR sign-ins (devicelink.go).
	deviceLinks *deviceLinks
}

// New builds the API handler.
func New(st *store.Store, vi *voice.Issuer, opts Options) *Server {
	s := &Server{
		store:     st,
		voice:     vi,
		mux:       http.NewServeMux(),
		opts:      opts,
		startedAt: time.Now(),
		presence:  newPresence(),
		events:    newHub(),
		mutes:     &serverMutes{users: map[muteKey]bool{}},
		pulled:    &pulledIn{until: map[muteKey]time.Time{}},
		rings:     &rings{byChannel: map[int64]*ringing{}},
		requests:  &requestCounter{},

		deviceLinks: newDeviceLinks(),
	}
	s.members = &notice{every: membersEvery, publish: func() {
		s.events.Publish(Event{Type: EventMembers}, admitted)
	}}
	trusted := opts.TrustedProxies
	if trusted == nil {
		trusted = DefaultTrustedProxies
	}
	s.guards = newGuards(trusted)

	// Server push; sign-in with the first message.
	s.mux.HandleFunc("GET /api/events", s.handleEvents)
	s.mux.HandleFunc("GET /api/registration", s.handleRegistration)
	// Rate limited per IP (guards.go).
	s.mux.HandleFunc("POST /api/register", s.limited(s.handleRegister))
	s.mux.HandleFunc("POST /api/register/check", s.limited(s.handleCheckRegistration))
	s.mux.HandleFunc("POST /api/register/username", s.limited(s.handleSuggestUsername))
	s.mux.HandleFunc("POST /api/login", s.limited(s.handleLogin))
	s.mux.HandleFunc("POST /api/login/params", s.limited(s.handleLoginParams))
	s.mux.HandleFunc("POST /api/recovery/params", s.limited(s.handleRecoveryParams))
	s.mux.HandleFunc("POST /api/recovery", s.limited(s.handleRecover))
	// Sign-in by QR code (devicelink.go); claiming waits for the approval.
	s.mux.HandleFunc("POST /api/device-links", s.limited(s.handleCreateDeviceLink))
	s.mux.HandleFunc("POST /api/device-links/{id}/approve", s.limited(s.authed(0, s.handleApproveDeviceLink)))
	s.mux.HandleFunc("POST /api/device-links/{id}/claim", s.handleClaimDeviceLink)
	s.mux.HandleFunc("DELETE /api/device-links/{id}", s.authed(0, s.handleCancelDeviceLink))
	s.mux.HandleFunc("POST /api/logout", s.authed(0, s.handleLogout))
	s.mux.HandleFunc("GET /api/me", s.authed(0, s.handleMe))
	s.mux.HandleFunc("PUT /api/me/last-channel", s.authed(0, s.handleSetLastChannel))
	s.mux.HandleFunc("PUT /api/me/presence", s.authed(0, s.handleSetPresence))
	s.mux.HandleFunc("PUT /api/me/status-text", s.authed(0, s.perAccount(s.guards.statusTexts, s.handleSetStatusText)))
	s.mux.HandleFunc("PUT /api/me/display-name", s.authed(0, s.perAccount(s.guards.displayNames, s.handleSetDisplayName)))
	s.mux.HandleFunc("PUT /api/me/hide-title", s.authed(0, s.handleSetHideTitle))
	s.mux.HandleFunc("GET /api/me/keys", s.authed(0, s.handleMyKeys))
	s.mux.HandleFunc("PUT /api/me/signing-key", s.authed(0, s.handleSetSigningKey))
	s.mux.HandleFunc("PUT /api/me/identity-binding", s.authed(0, s.handleSetIdentityBinding))
	// Check the current password: rate limited.
	s.mux.HandleFunc("POST /api/me/password", s.limited(s.authed(0, s.handleChangePassword)))
	s.mux.HandleFunc("PUT /api/me/backup-keys", s.limited(s.authed(0, s.handleReplaceBackupKeys)))
	s.mux.HandleFunc("DELETE /api/me", s.limited(s.authed(0, s.handleDeleteMe)))
	s.mux.HandleFunc("GET /api/signing-keys", s.authed(perm.ViewChannel, s.handleSigningKeys))
	s.mux.HandleFunc("GET /api/members", s.authed(perm.ViewChannel, s.handleMembers))
	s.mux.HandleFunc("PUT /api/me/avatar", s.authed(0, s.handleSetAvatar))
	s.mux.HandleFunc("DELETE /api/me/avatar", s.authed(0, s.handleDeleteAvatar))
	s.mux.HandleFunc("GET /api/users/{id}/avatar", s.authed(0, s.handleAvatar))
	s.mux.HandleFunc("GET /api/users/pending", s.authed(perm.Admin, s.handlePendingUsers))
	s.mux.HandleFunc("POST /api/users/{id}/approve", s.authed(perm.Admin, s.handleApproveUser))
	s.mux.HandleFunc("POST /api/users/{id}/reject", s.authed(perm.Admin, s.handleRejectUser))
	s.mux.HandleFunc("GET /api/users/banned", s.authed(perm.Admin, s.handleBannedUsers))
	s.mux.HandleFunc("POST /api/users/{id}/ban", s.authed(perm.Admin, s.handleBanUser))
	s.mux.HandleFunc("DELETE /api/users/{id}/ban", s.authed(perm.Admin, s.handleUnbanUser))
	s.mux.HandleFunc("DELETE /api/users/{id}", s.authed(perm.Admin, s.handleDeleteUser))
	s.mux.HandleFunc("PUT /api/users/{id}/roles", s.authed(perm.Admin, s.handleSetUserRoles))
	s.mux.HandleFunc("PUT /api/users/{id}/status-text", s.authed(perm.Admin, s.handleSetBotStatusText))
	s.mux.HandleFunc("PUT /api/users/{id}/title", s.authed(perm.Admin, s.handleSetTitle))

	// Roles for channel overrides.
	s.mux.HandleFunc("GET /api/roles", s.authed(perm.ManageChannels, s.handleRoles))
	s.mux.HandleFunc("POST /api/roles", s.authed(perm.Admin, s.handleCreateRole))
	s.mux.HandleFunc("PATCH /api/roles/{id}", s.authed(perm.Admin, s.handleUpdateRole))
	s.mux.HandleFunc("DELETE /api/roles/{id}", s.authed(perm.Admin, s.handleDeleteRole))

	s.mux.HandleFunc("GET /api/server", s.authed(0, s.handleServerInfo))
	s.mux.HandleFunc("PATCH /api/server", s.authed(perm.Admin, s.handleUpdateServer))
	s.mux.HandleFunc("GET /api/server/log", s.authed(perm.Admin, s.handleServerLog))
	s.mux.HandleFunc("PUT /api/server/afk", s.authed(perm.Admin, s.handleSetAFK))
	s.mux.HandleFunc("PUT /api/server/header", s.authed(perm.Admin, s.handleSetHeader))
	s.mux.HandleFunc("GET /api/server/audit", s.authed(perm.Admin, s.handleAuditLog))
	s.mux.HandleFunc("GET /api/server/icon", s.authed(0, s.handleServerIcon))
	// Dogan (docs/dogan.md): owner only; registration callback without login.
	s.mux.HandleFunc("GET /api/server/dogan", s.authed(0, s.handleDogan))
	s.mux.HandleFunc("PUT /api/server/dogan", s.limited(s.authed(0, s.handleSetDogan)))
	s.mux.HandleFunc("PUT /api/server/dogan/listing", s.limited(s.authed(0, s.handleSetDoganListing)))
	s.mux.HandleFunc("PUT /api/server/dogan/share", s.limited(s.authed(0, s.handleSetDoganShare)))
	s.mux.HandleFunc("GET /api/dogan/challenge", s.limited(s.handleDoganChallenge))
	s.mux.HandleFunc("PUT /api/server/icon", s.authed(perm.Admin, s.handleSetServerIcon))
	s.mux.HandleFunc("DELETE /api/server/icon", s.authed(perm.Admin, s.handleDeleteServerIcon))

	s.mux.HandleFunc("POST /api/invites", s.authed(perm.Admin, s.handleCreateInvite))
	s.mux.HandleFunc("GET /api/invites", s.authed(perm.Admin, s.handleInvites))
	s.mux.HandleFunc("DELETE /api/invites/{id}", s.authed(perm.Admin, s.handleRevokeInvite))
	s.mux.HandleFunc("POST /api/guest-invites", s.authed(perm.Admin, s.handleCreateGuestInvite))
	s.mux.HandleFunc("GET /api/guest-invites", s.authed(perm.Admin, s.handleGuestInvites))
	s.mux.HandleFunc("DELETE /api/guest-invites/{id}", s.authed(perm.Admin, s.handleRevokeGuestInvite))
	s.mux.HandleFunc("GET /api/guests", s.authed(perm.ViewChannel, s.handleGuests))

	// Guests (guests.go): own sessions, never through authed().
	s.mux.HandleFunc("POST /api/guest", s.limited(s.handleGuestJoin))
	s.mux.HandleFunc("GET /api/guest", s.guestAuthed(s.handleGuestMe))
	s.mux.HandleFunc("DELETE /api/guest", s.guestAuthed(s.handleGuestLeave))
	s.mux.HandleFunc("POST /api/guest/voice", s.guestAuthed(s.handleGuestVoice))

	// Event sounds (docs/sounds.md).
	s.mux.HandleFunc("GET /api/sounds", s.authed(0, s.handleSounds))
	s.mux.HandleFunc("GET /api/sounds/{event}", s.authed(0, s.handleSound))
	s.mux.HandleFunc("PUT /api/sounds/{event}", s.authed(perm.Admin, s.handleSetSound))
	s.mux.HandleFunc("DELETE /api/sounds/{event}", s.authed(perm.Admin, s.handleDeleteSound))

	// Channel routes check channel permissions in the handler.
	s.mux.HandleFunc("GET /api/channels", s.authed(0, s.handleListChannels))
	s.mux.HandleFunc("POST /api/channels", s.authed(perm.ManageChannels, s.handleCreateChannel))
	// Direct messages (store.OpenDirect).
	s.mux.HandleFunc("POST /api/direct", s.authed(0, s.handleOpenDirect))
	s.mux.HandleFunc("PUT /api/channels/order", s.authed(perm.ManageChannels, s.handleReorderChannels))
	s.mux.HandleFunc("PATCH /api/channels/{id}", s.authed(perm.ManageChannels, s.handleUpdateChannel))
	s.mux.HandleFunc("DELETE /api/channels/{id}", s.authed(perm.ManageChannels, s.handleDeleteChannel))
	s.mux.HandleFunc("GET /api/channels/{id}/overrides", s.authed(perm.ManageChannels, s.handleChannelOverrides))
	s.mux.HandleFunc("PUT /api/channels/{id}/overrides", s.authed(perm.ManageChannels, s.handleSetChannelOverrides))
	s.mux.HandleFunc("POST /api/channels/{id}/voice", s.authed(0, s.handleJoinVoice))
	s.mux.HandleFunc("GET /api/calls", s.authed(0, s.handleCalls))
	s.mux.HandleFunc("POST /api/channels/{id}/ring", s.authed(0, s.perAccount(s.guards.ringing, s.handleRing)))
	s.mux.HandleFunc("DELETE /api/channels/{id}/ring", s.authed(0, s.handleStopRing))
	s.mux.HandleFunc("PUT /api/channels/{id}/voice/{uid}/mute", s.authed(0, s.handleMuteVoice))
	s.mux.HandleFunc("DELETE /api/channels/{id}/voice/{uid}", s.authed(0, s.handleKickVoice))
	s.mux.HandleFunc("POST /api/channels/{id}/voice/{uid}/move", s.authed(0, s.handleMoveVoice))
	s.mux.HandleFunc("PUT /api/channels/{id}/voice/guests/{gid}/mute", s.authed(0, s.handleMuteGuest))
	s.mux.HandleFunc("DELETE /api/channels/{id}/voice/guests/{gid}", s.authed(0, s.handleKickGuest))

	// Text messages.
	s.mux.HandleFunc("GET /api/channels/{id}/messages", s.authed(0, s.handleMessages))
	s.mux.HandleFunc("POST /api/channels/{id}/messages", s.authed(0, s.perAccount(s.guards.messages, s.handlePostMessage)))
	s.mux.HandleFunc("PATCH /api/channels/{id}/messages/{mid}", s.authed(0, s.perAccount(s.guards.messages, s.handleEditMessage)))
	s.mux.HandleFunc("DELETE /api/channels/{id}/messages/{mid}", s.authed(0, s.handleDeleteMessage))
	s.mux.HandleFunc("POST /api/channels/{id}/messages/{mid}/reactions", s.authed(0, s.perAccount(s.guards.reactions, s.handleAddReaction)))
	s.mux.HandleFunc("DELETE /api/channels/{id}/messages/{mid}/reactions/{rid}", s.authed(0, s.handleRemoveReaction))
	s.mux.HandleFunc("POST /api/channels/{id}/attachments", s.authed(0, s.handleUpload))
	s.mux.HandleFunc("POST /api/channels/{id}/attachments/copy", s.authed(0, s.handleCopyAttachment))
	s.mux.HandleFunc("GET /api/channels/{id}/attachments/{aid}", s.authed(0, s.handleAttachment))
	s.mux.HandleFunc("PUT /api/channels/{id}/attachments/{aid}/poster", s.authed(0, s.handleSetPoster))
	s.mux.HandleFunc("GET /api/channels/{id}/attachments/{aid}/poster", s.authed(0, s.handlePoster))
	s.mux.HandleFunc("PUT /api/channels/{id}/read", s.authed(0, s.handleMarkRead))
	s.mux.HandleFunc("GET /api/channels/{id}/motd", s.authed(0, s.handleGetMotd))
	s.mux.HandleFunc("PUT /api/channels/{id}/motd", s.authed(perm.Admin, s.handleSetMotd))
	s.mux.HandleFunc("DELETE /api/channels/{id}/motd", s.authed(perm.Admin, s.handleClearMotd))
	s.mux.HandleFunc("PUT /api/channels/{id}/motd/seen", s.authed(0, s.handleMotdSeen))
	s.mux.HandleFunc("GET /api/channels/{id}/minutes", s.authed(0, s.handleGetMinutes))
	s.mux.HandleFunc("POST /api/channels/{id}/minutes", s.authed(0, s.handleStartMinutes))
	s.mux.HandleFunc("GET /api/channels/{id}/minutes/templates", s.authed(0, s.handleMinutesTemplates))
	s.mux.HandleFunc("POST /api/channels/{id}/minutes/templates", s.authed(perm.ManageChannels, s.handleAddMinutesTemplate))
	s.mux.HandleFunc("PUT /api/channels/{id}/minutes/templates/{tid}", s.authed(perm.ManageChannels, s.handleUpdateMinutesTemplate))
	s.mux.HandleFunc("DELETE /api/channels/{id}/minutes/templates/{tid}", s.authed(perm.ManageChannels, s.handleDeleteMinutesTemplate))
	s.mux.HandleFunc("DELETE /api/channels/{id}/minutes/{mid}", s.authed(0, s.handleEndMinutes))
	s.mux.HandleFunc("GET /api/channels/{id}/minutes/{mid}/updates", s.authed(0, s.handleMinutesUpdates))
	s.mux.HandleFunc("POST /api/channels/{id}/minutes/{mid}/updates", s.authed(0, s.handleAddMinutesUpdate))
	s.mux.HandleFunc("POST /api/channels/{id}/minutes/{mid}/compact", s.authed(0, s.handleCompactMinutes))
	s.mux.HandleFunc("GET /api/channels/{id}/keys", s.authed(0, s.handleMyChannelKeys))
	s.mux.HandleFunc("GET /api/channels/{id}/keys/missing", s.authed(0, s.handleMissingChannelKeys))
	s.mux.HandleFunc("POST /api/channels/{id}/keys", s.authed(0, s.handleAddChannelKeys))
	s.mux.HandleFunc("DELETE /api/channels/{id}/keys/{version}", s.authed(0, s.handleDropChannelKey))

	return s
}

// ServeHTTP adds CORS headers and dispatches to the API routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Range")
	h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
	h.Set("Access-Control-Max-Age", "600")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Event socket: plain writer; counted as a request, never an error.
	if r.URL.Path == "/api/events" {
		s.requests.add(time.Now(), false)
		s.mux.ServeHTTP(w, r)
		return
	}
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	s.mux.ServeHTTP(rec, r)
	s.requests.add(time.Now(), rec.status >= http.StatusInternalServerError)
}

// principal is the authenticated caller of a request.
type principal struct {
	user  store.User
	perms perm.Set
	token string
	// channels: permissions in channels with overrides; event connections
	// only (sessionPrincipal).
	channels map[int64]perm.Set
}

type ctxKey struct{}

func caller(ctx context.Context) principal {
	p, _ := ctx.Value(ctxKey{}).(principal)
	return p
}

// authed wraps h so that it only runs for a valid session holding need.
func (s *Server) authed(need perm.Set, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		user, perms, err := s.sessionUser(r.Context(), token)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		if need != 0 && !perms.Has(need) {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, principal{user: user, perms: perms, token: token})
		h(w, r.WithContext(ctx))
	}
}

// sessionUser resolves a session token and keeps a used session alive (SessionLifetime from its last use).
func (s *Server) sessionUser(ctx context.Context, token string) (store.User, perm.Set, error) {
	hash := auth.HashToken(token)
	user, perms, expires, err := s.store.SessionUser(ctx, hash)
	if err != nil {
		return store.User{}, 0, err
	}
	if renewed, due := renewal(time.Now(), expires); due {
		if err := s.store.RenewSession(ctx, hash, renewed); err != nil {
			slog.WarnContext(ctx, "renew session", "err", err)
		}
	}
	return user, perms, nil
}

// renewal is the new expiry of a session used at now, due once the old one is a renewal period behind it.
func renewal(now, expires time.Time) (time.Time, bool) {
	renewed := now.Add(SessionLifetime)
	return renewed, renewed.Sub(expires) >= sessionRenewal
}

// decode reads a JSON body into v, rejecting unknown fields and oversize bodies.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write response", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal")
}
