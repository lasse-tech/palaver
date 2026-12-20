-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- End-to-end encrypted text messages, see docs/e2ee.md. The server stores
-- only opaque blobs: wrapped keys, sealed channel keys, ciphertext.

-- kdf_salt NULL: an account from before the scheme; it logs in with the
-- plain password once and then sets up keys.
ALTER TABLE users ADD COLUMN kdf_salt bytea;
ALTER TABLE users ADD COLUMN public_key bytea;
ALTER TABLE users ADD COLUMN wrapped_private_key bytea;

-- Five single-use backup keys per account: the private key wrapped with
-- each, and SHA-256 of the verifier derived from it.
CREATE TABLE recovery_codes (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id             bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    verifier_hash       bytea       NOT NULL UNIQUE,
    wrapped_private_key bytea       NOT NULL,
    used_at             timestamptz
);

CREATE INDEX recovery_codes_user_id_idx ON recovery_codes (user_id);

-- A channel key per channel, version and member, sealed to the member's
-- public key by another member's client.
CREATE TABLE channel_keys (
    channel_id bigint      NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    version    int         NOT NULL CHECK (version > 0),
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    sealed     bytea       NOT NULL,
    created_by bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (channel_id, version, user_id)
);

-- key_version NULL: plain text (the landing channel), body is UTF-8.
-- Otherwise body is nonce || AES-GCM ciphertext.
CREATE TABLE messages (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    channel_id  bigint      NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    author_id   bigint      REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    key_version int,
    body        bytea       NOT NULL
);

CREATE INDEX messages_channel_id_idx ON messages (channel_id, id);

-- Per-install secrets. fake_salt makes login answers for unknown usernames
-- look like real ones.
CREATE TABLE server_secrets (
    name  text  PRIMARY KEY,
    value bytea NOT NULL
);

INSERT INTO server_secrets (name, value)
VALUES ('fake_salt', decode(replace(gen_random_uuid()::text || gen_random_uuid()::text, '-', ''), 'hex'));
