-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The account hides its title (given or from a role).
ALTER TABLE users ADD COLUMN hide_title boolean NOT NULL DEFAULT false;
