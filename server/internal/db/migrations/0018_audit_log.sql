-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The audit log: who changed what on the server, for admins
-- (docs/audit.md). Metadata only: never message text, ciphertext, secrets,
-- invite codes or file contents. Entries (IP addresses included) are
-- pruned after PALAVER_AUDIT_DAYS (default 14).
--
-- Names are copied at the time of the event, so entries stay readable after
-- renames and deletions; the IDs only link to what still exists. Channels
-- and targets have no foreign keys for that reason.
CREATE TABLE audit_log (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at           timestamptz NOT NULL DEFAULT clock_timestamp(),
    actor_id     bigint      REFERENCES users (id) ON DELETE SET NULL,
    actor_name   text,
    action       text        NOT NULL,
    target_type  text,
    target_id    bigint,
    target_name  text,
    channel_id   bigint,
    channel_name text,
    details      jsonb,
    ip           inet
);

-- Newest first is the primary key; filters page by id within them.
CREATE INDEX audit_log_action_idx ON audit_log (action, id);
CREATE INDEX audit_log_actor_idx ON audit_log (actor_id, id);
-- Hourly pruning.
CREATE INDEX audit_log_at_idx ON audit_log (at);
