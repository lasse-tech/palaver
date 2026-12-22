-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Message of the day: when it goes (auto, ack, never) and its banner colour; require_ack kept for older clients.
ALTER TABLE channel_motd ADD COLUMN dismiss text NOT NULL DEFAULT 'auto' CHECK (dismiss IN ('auto', 'ack', 'never'));
ALTER TABLE channel_motd ADD COLUMN tone text NOT NULL DEFAULT 'brass' CHECK (tone IN ('brass', 'live', 'pulse', 'none'));
UPDATE channel_motd SET dismiss = 'ack' WHERE require_ack;
