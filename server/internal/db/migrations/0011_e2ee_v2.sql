-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Version 2 of end-to-end encryption (docs/e2ee.md).

-- Ed25519 public key for signed messages and reactions. The private key is
-- derived from the identity key on the device; the server keeps only the
-- public half, set once.
ALTER TABLE users ADD COLUMN signing_key bytea;

-- Set when someone who held a channel's key lost access in a way the server
-- cannot see afterwards: the account is deleted, and its keys with it.
-- Holders who merely lost the view permission are found by query. Cleared
-- when a client creates the next key version.
ALTER TABLE channels ADD COLUMN key_rotation_needed boolean NOT NULL DEFAULT false;

CREATE FUNCTION mark_key_rotation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE channels SET key_rotation_needed = true
    WHERE id IN (SELECT channel_id FROM channel_keys WHERE user_id = OLD.id);
    RETURN OLD;
END;
$$;

CREATE TRIGGER users_mark_key_rotation BEFORE DELETE ON users
    FOR EACH ROW EXECUTE FUNCTION mark_key_rotation();
