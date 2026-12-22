-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Titles next to names: one an admin gives a member, or the highest role shown as a title.
ALTER TABLE users ADD COLUMN title text NOT NULL DEFAULT '';
ALTER TABLE roles ADD COLUMN title boolean NOT NULL DEFAULT false;
