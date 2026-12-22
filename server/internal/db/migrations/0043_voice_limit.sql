-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Voice channel user limit; 0: none.
ALTER TABLE channels ADD COLUMN user_limit integer NOT NULL DEFAULT 0 CHECK (user_limit >= 0);
