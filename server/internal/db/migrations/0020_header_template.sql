-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- How the sidebar head shows the server's picture, name and address: one of
-- the templates the admin picks from (store.HeaderTemplates). The names are
-- stored; never rename one.
ALTER TABLE server_profile
    ADD COLUMN header_template text NOT NULL DEFAULT 'classic'
        CHECK (header_template IN ('classic', 'calm', 'fibonacci', 'seal', 'switcher', 'watermark'));
