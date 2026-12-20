-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The server's picture, set by an admin; one row at most. Same format as
-- avatars (square PNG, see internal/avatar).
CREATE TABLE server_icon (
    singleton  boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    image      bytea       NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
