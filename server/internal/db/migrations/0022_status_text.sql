-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- A member's own status text ("raidet heute bis 23 Uhr"), shown in the
-- profile card and the member list; empty: none. Not encrypted: like the
-- display name, it is part of the profile everyone on the server sees.
ALTER TABLE users ADD COLUMN status_text text NOT NULL DEFAULT ''
    CHECK (char_length(status_text) <= 128);
