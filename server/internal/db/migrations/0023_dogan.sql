-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The link to Dogan, the service that watches this server
-- (internal/dogan). The Ed25519 seed signs every heartbeat; it is made
-- once and kept, so a restart does not need a new enrollment. server_id
-- and dogan_url are set once enrolled; code_hash is the SHA-256 of the
-- enrollment code used, so a new code in palaverd.env enrolls again.
CREATE TABLE dogan_link (
    singleton    boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    signing_seed bytea   NOT NULL CHECK (length(signing_seed) = 32),
    dogan_url    text,
    server_id    text,
    code_hash    bytea,
    enrolled_at  timestamptz
);
