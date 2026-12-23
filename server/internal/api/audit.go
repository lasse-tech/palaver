// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/lasse-tech/palaver/server/internal/store"
)

// Audit log actions (docs/audit.md). Stored: never rename.
const (
	auditRegistered         = "account_registered"
	auditLogin              = "login"
	auditLoginFailed        = "login_failed"
	auditLogout             = "logout"
	auditDeviceLinked       = "device_linked"
	auditPasswordChanged    = "password_changed"
	auditPasswordFailed     = "password_check_failed"
	auditRecovered          = "account_recovered"
	auditRecoveryFailed     = "recovery_failed"
	auditBackupKeysReplaced = "backup_keys_replaced"
	auditSigningKeySet      = "signing_key_set"
	auditIdentityBound      = "identity_binding_set"
	auditAccountDeleted     = "account_deleted"
	auditAvatarSet          = "avatar_set"
	auditAvatarRemoved      = "avatar_removed"
	auditDisplayNameChanged = "display_name_changed"

	auditUserApproved = "user_approved"
	auditUserRejected = "user_rejected"
	auditUserBanned   = "user_banned"
	auditUserUnbanned = "user_unbanned"
	auditUserDeleted  = "user_deleted"
	auditUserRoles    = "user_roles_changed"
	auditBotStatusSet = "bot_status_set"
	auditUserTitle    = "user_title_set"

	auditRoleCreated = "role_created"
	auditRoleUpdated = "role_updated"
	auditRoleDeleted = "role_deleted"

	auditServerRenamed      = "server_renamed"
	auditServerSubtitle     = "server_subtitle_changed"
	auditServerIconSet      = "server_icon_set"
	auditServerIconRemoved  = "server_icon_removed"
	auditAFKChanged         = "afk_changed"
	auditHeaderChanged      = "server_header_changed"
	auditInviteCreated      = "invite_created"
	auditGuestInviteCreated = "guest_invite_created"
	auditInviteRevoked      = "invite_revoked"
	auditGuestInviteRevoked = "guest_invite_revoked"
	auditSoundSet           = "sound_set"
	auditSoundRemoved       = "sound_removed"
	auditDoganConsent       = "dogan_consent_changed"
	auditDoganListing       = "dogan_listing_changed"
	auditDoganShare         = "dogan_share_changed"

	auditChannelCreated    = "channel_created"
	auditChannelUpdated    = "channel_updated"
	auditChannelDeleted    = "channel_deleted"
	auditChannelOverrides  = "channel_overrides_changed"
	auditChannelsReordered = "channels_reordered"
	auditMotdSet           = "motd_set"
	auditMotdCleared       = "motd_cleared"
	auditMessageDeleted    = "message_deleted"
	auditUpload            = "attachment_uploaded"
	auditChannelKey        = "channel_key_created"
	auditChannelKeyDrop    = "channel_key_dropped"
	auditMinutesStarted    = "minutes_started"
	auditMinutesEnded      = "minutes_ended"
	auditTemplateSet       = "minutes_template_set"
	auditTemplateDeleted   = "minutes_template_deleted"

	auditVoiceJoined = "voice_joined"
	auditVoiceKicked = "voice_kicked"
	auditVoiceMoved  = "voice_moved"
	auditVoiceMuted  = "voice_muted"
	auditVoiceUnmute = "voice_unmuted"

	auditGuestAdmitted = "guest_admitted"
)

// AuditInviteCreated is the action for palaverd invite.
const AuditInviteCreated = auditInviteCreated

// AuditUserRoles is the action for palaverd grant.
const AuditUserRoles = auditUserRoles

// AuditServerRenamed and AuditServerSubtitle are the actions for palaverd
// profile.
const (
	AuditServerRenamed  = auditServerRenamed
	AuditServerSubtitle = auditServerSubtitle
)

// auditActions lists all actions in filter order.
var auditActions = []string{
	auditRegistered, auditLogin, auditLoginFailed, auditLogout, auditDeviceLinked, auditPasswordChanged, auditPasswordFailed,
	auditRecovered, auditRecoveryFailed, auditBackupKeysReplaced, auditSigningKeySet, auditIdentityBound, auditAccountDeleted,
	auditAvatarSet, auditAvatarRemoved, auditDisplayNameChanged,
	auditUserApproved, auditUserRejected, auditUserBanned, auditUserUnbanned, auditUserDeleted, auditUserRoles, auditBotStatusSet, auditUserTitle,
	auditRoleCreated, auditRoleUpdated, auditRoleDeleted,
	auditServerRenamed, auditServerSubtitle, auditServerIconSet, auditServerIconRemoved, auditAFKChanged, auditHeaderChanged, auditInviteCreated, auditGuestInviteCreated, auditInviteRevoked, auditGuestInviteRevoked, auditSoundSet,
	auditSoundRemoved, auditDoganConsent, auditDoganListing, auditDoganShare,
	auditChannelCreated, auditChannelUpdated, auditChannelDeleted, auditChannelOverrides, auditChannelsReordered,
	auditMotdSet, auditMotdCleared, auditMessageDeleted, auditUpload, auditChannelKey, auditChannelKeyDrop,
	auditMinutesStarted, auditMinutesEnded, auditTemplateSet, auditTemplateDeleted,
	auditVoiceJoined, auditVoiceKicked, auditVoiceMoved, auditVoiceMuted, auditVoiceUnmute,
	auditGuestAdmitted,
}

// DefaultAuditDays is the audit retention unless PALAVER_AUDIT_DAYS is set.
const DefaultAuditDays = 14

// auditTimeout bounds writing one entry.
const auditTimeout = 5 * time.Second

// Paging of GET /api/server/audit.
const (
	defaultAuditPage = 50
	maxAuditPage     = 200
)

// auditOpt fills in part of an audit record.
type auditOpt func(*store.AuditRecord)

// actor sets the actor for requests without a signed-in caller; empty
// name: looked up.
func actor(id int64, name string) auditOpt {
	return func(rec *store.AuditRecord) {
		rec.ActorID, rec.ActorName = &id, name
	}
}

// actorGone drops the actor ID, keeping the name.
func actorGone(rec *store.AuditRecord) {
	rec.ActorID = nil
}

// target sets the target; name may be empty for users and roles (looked
// up).
func target(kind string, id int64, name string) auditOpt {
	return func(rec *store.AuditRecord) {
		rec.TargetType, rec.TargetID, rec.TargetName = kind, &id, name
	}
}

// targetName names a target without an ID (a sound event, the server).
func targetName(kind, name string) auditOpt {
	return func(rec *store.AuditRecord) {
		rec.TargetType, rec.TargetName = kind, name
	}
}

// inChannel sets the channel; direct-message entries are dropped.
func inChannel(c store.Channel) auditOpt {
	return func(rec *store.AuditRecord) {
		id := c.ID
		rec.ChannelID = &id
		rec.ChannelName = c.Name
		if c.Direct {
			detail(directMarker, true)(rec)
		}
	}
}

// directMarker marks a direct-message entry (not written).
const directMarker = "direct"

// detail adds one detail; metadata only.
func detail(key string, value any) auditOpt {
	return func(rec *store.AuditRecord) {
		if rec.Details == nil {
			rec.Details = map[string]any{}
		}
		rec.Details[key] = value
	}
}

// audit writes an audit entry with the caller as actor and the client IP;
// failures are logged only.
func (s *Server) audit(r *http.Request, action string, opts ...auditOpt) {
	rec := store.AuditRecord{Action: action, IP: s.guards.clientIP(r)}
	if p := caller(r.Context()); p.user.ID != 0 {
		id := p.user.ID
		rec.ActorID, rec.ActorName = &id, p.user.DisplayName
	}
	for _, o := range opts {
		o(&rec)
	}
	if rec.Details[directMarker] == true {
		return
	}
	// Written even if the client is gone.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), auditTimeout)
	defer cancel()
	if err := s.store.AddAudit(ctx, rec); err != nil {
		slog.ErrorContext(ctx, "write audit log", "action", action, "err", err)
	}
}

// userName returns an account's display name; empty if not found.
func (s *Server) userName(r *http.Request, id int64) string {
	name, err := s.store.DisplayName(r.Context(), id)
	if err != nil {
		slog.DebugContext(r.Context(), "audit: look up name", "user", id, "err", err)
	}
	return name
}

// roles returns the roles by ID; empty if they cannot be loaded.
func (s *Server) roles(r *http.Request) map[int64]store.Role {
	roles, err := s.store.Roles(r.Context())
	if err != nil {
		slog.WarnContext(r.Context(), "audit: load roles", "err", err)
	}
	out := make(map[int64]store.Role, len(roles))
	for _, ro := range roles {
		out[ro.ID] = ro
	}
	return out
}

// roleNames names role IDs (the ID for unknown ones).
func roleNames(roles map[int64]store.Role, ids []int64) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if ro, ok := roles[id]; ok {
			out = append(out, ro.Name)
		} else {
			out = append(out, strconv.FormatInt(id, 10))
		}
	}
	slices.Sort(out)
	return out
}

// auditOverrides describes channel overrides for the audit log.
func auditOverrides(roles map[int64]store.Role, overrides []store.Override) []map[string]any {
	out := make([]map[string]any, 0, len(overrides))
	for _, o := range overrides {
		out = append(out, map[string]any{
			"role": roleNames(roles, []int64{o.RoleID})[0], "allow": o.Allow.Flags(), "deny": o.Deny.Flags(),
		})
	}
	return out
}

// change is a detail's old and new value.
func change(from, to any) map[string]any {
	return map[string]any{"from": from, "to": to}
}

// handleAuditLog lists audit entries newest first (admins): ?before=,
// ?limit= (max maxAuditPage), ?action=, ?actor=; plus all actions and the
// retention.
func (s *Server) handleAuditLog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.AuditFilter{Limit: defaultAuditPage, Action: q.Get("action")}
	var ok bool
	if f.Before, ok = positiveParam(q.Get("before")); !ok {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	limit, ok := positiveParam(q.Get("limit"))
	if !ok || limit > maxAuditPage {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if limit > 0 {
		f.Limit = int(limit)
	}
	if f.Action != "" && !slices.Contains(auditActions, f.Action) {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	actorID, ok := positiveParam(q.Get("actor"))
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if actorID > 0 {
		f.ActorID = &actorID
	}
	entries, err := s.store.AuditLog(r.Context(), f)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Entries       []store.AuditEntry `json:"entries"`
		Actions       []string           `json:"actions"`
		RetentionDays int                `json:"retention_days"`
	}{entries, auditActions, s.auditDays()})
}

// auditDays is the configured retention.
func (s *Server) auditDays() int {
	if s.opts.AuditDays > 0 {
		return s.opts.AuditDays
	}
	return DefaultAuditDays
}

// positiveParam parses an optional positive ID or count; "" is 0.
func positiveParam(v string) (int64, bool) {
	if v == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(v, 10, 64)
	return n, err == nil && n > 0
}
