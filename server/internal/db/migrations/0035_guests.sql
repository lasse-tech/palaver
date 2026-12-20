-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Guests (#170): voice only, without an account. A guest invite admits to
-- one voice channel; a guest session is not a row in users, so guests never
-- see channels, members or channel keys. Kept apart from invites so that a
-- guest code can never register an account.
CREATE TABLE guest_invites (
    code_hash    bytea       PRIMARY KEY,
    channel_id   bigint      NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    speak        boolean     NOT NULL,
    screen_share boolean     NOT NULL,
    created_by   bigint      REFERENCES users (id) ON DELETE SET NULL,
    max_uses     int         NOT NULL CHECK (max_uses > 0),
    uses         int         NOT NULL DEFAULT 0,
    expires_at   timestamptz NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- Rights and expiry copied from the invite; deleted on kick or leave.
CREATE TABLE guest_sessions (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token_hash   bytea       NOT NULL UNIQUE,
    channel_id   bigint      NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    display_name text        NOT NULL,
    speak        boolean     NOT NULL,
    screen_share boolean     NOT NULL,
    expires_at   timestamptz NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
