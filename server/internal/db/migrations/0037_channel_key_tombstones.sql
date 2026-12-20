-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- A dropped channel key slot stays as a tombstone (#171): its member still
-- counts as a holder of that version, so losing access later still asks for
-- a rotation. Sealing the version for the member again revives the row.
ALTER TABLE channel_keys ALTER COLUMN sealed DROP NOT NULL,
    ADD COLUMN dropped_at timestamptz,
    ADD CONSTRAINT channel_keys_dropped CHECK ((sealed IS NULL) = (dropped_at IS NOT NULL));
