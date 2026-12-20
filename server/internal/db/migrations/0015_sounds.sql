-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Sounds for events in voice and chat (docs/sounds.md), uploaded by admins:
-- one Ogg Opus file per event, English only. The event names are checked
-- by the API (sound.Events).
CREATE TABLE sounds (
    event      text        PRIMARY KEY,
    data       bytea       NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
