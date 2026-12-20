-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Profile pictures, normalized by the server (square PNG, see internal/avatar).
-- The version clients cache by is updated_at in milliseconds.
CREATE TABLE avatars (
    user_id    bigint      PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    image      bytea       NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
