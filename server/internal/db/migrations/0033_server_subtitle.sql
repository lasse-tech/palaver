-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- A line under the server's name, e.g. the branch of an organisation; empty: none.
ALTER TABLE server_profile ADD COLUMN subtitle text NOT NULL DEFAULT '';
