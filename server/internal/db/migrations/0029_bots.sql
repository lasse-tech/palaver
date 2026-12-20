-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Bot accounts (docs/bot.md): ordinary members whose clients show a "BOT"
-- badge. Only an admin makes one, by an invite marked as a bot invite; the
-- flag gives no rights of its own.
ALTER TABLE users ADD COLUMN bot boolean NOT NULL DEFAULT false;
ALTER TABLE invites ADD COLUMN bot boolean NOT NULL DEFAULT false;
