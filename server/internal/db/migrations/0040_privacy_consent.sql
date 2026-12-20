-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Consent to the server's privacy policy at sign-up (PALAVER_PRIVACY_URL):
-- when, and to which address. Null: the server asked for none.
ALTER TABLE users
    ADD COLUMN privacy_accepted_at timestamptz,
    ADD COLUMN privacy_url text,
    ADD CONSTRAINT users_privacy_check CHECK ((privacy_accepted_at IS NULL) = (privacy_url IS NULL));
