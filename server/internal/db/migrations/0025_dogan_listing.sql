-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The owner's second, separate consent (docs/dogan.md): Dogan shows the
-- server on its public list of outposts. Requires the consent to Dogan;
-- declining that clears this too. When, by whom and to which version of
-- the listing text.
ALTER TABLE dogan_link
    ADD COLUMN listed      boolean NOT NULL DEFAULT false,
    ADD COLUMN listed_at   timestamptz,
    ADD COLUMN listed_by   bigint REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN listed_text int;
