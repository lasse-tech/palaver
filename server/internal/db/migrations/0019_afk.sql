-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The AFK channel: the desktop app moves its user there after afk_minutes
-- without input, or when the screen locks or the machine goes to sleep.
-- NULL: no AFK channel. Independent of this, palaverd disconnects anyone
-- from voice after 60 minutes without input (api.voiceTimeout).
ALTER TABLE server_profile
    ADD COLUMN afk_channel_id bigint REFERENCES channels (id) ON DELETE SET NULL,
    ADD COLUMN afk_minutes    int    NOT NULL DEFAULT 15 CHECK (afk_minutes BETWEEN 15 AND 60);
