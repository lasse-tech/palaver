-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The server's owner: the one account that decides whether the server
-- reports to Dogan. NULL until known; palaverd then takes the oldest
-- account with the admin permission (store.ServerOwner), and
-- `palaverd owner <username>` sets it by hand.
ALTER TABLE server_profile ADD COLUMN owner_id bigint REFERENCES users (id) ON DELETE SET NULL;

-- The owner's decision about Dogan (docs/dogan.md): NULL while undecided,
-- 'agreed' or 'declined'; when, by whom and to which version of the
-- consent text. consent_by is NULL when palaverd.env enrolled the server
-- (the operator configured it). public_url is the address the owner's
-- client used, for servers without PALAVER_PUBLIC_URL. leave_pending: the
-- owner switched monitoring off, and Dogan has not confirmed the deletion
-- yet.
ALTER TABLE dogan_link
    ADD COLUMN consent       text CHECK (consent IN ('agreed', 'declined')),
    ADD COLUMN consent_at    timestamptz,
    ADD COLUMN consent_by    bigint REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN consent_text  int,
    ADD COLUMN public_url    text,
    ADD COLUMN leave_pending boolean NOT NULL DEFAULT false;

-- Servers enrolled through palaverd.env were configured by their operator.
UPDATE dogan_link SET consent = 'agreed', consent_at = enrolled_at WHERE server_id IS NOT NULL;
