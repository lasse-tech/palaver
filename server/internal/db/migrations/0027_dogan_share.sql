-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Which live counts the owner releases (docs/dogan.md, "Released
-- counts"): switched off, palaverd does not send the count at all, and
-- Dogan and its public list show that it was withheld.
ALTER TABLE dogan_link
    ADD COLUMN share_online  boolean NOT NULL DEFAULT true,
    ADD COLUMN share_voice   boolean NOT NULL DEFAULT true,
    ADD COLUMN share_streams boolean NOT NULL DEFAULT true;
