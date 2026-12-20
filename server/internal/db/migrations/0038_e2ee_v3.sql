-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- E2EE version 3 (#171, docs/e2ee.md): a member's signature over their
-- X25519 public key with their signing key, and the sealer's signature over
-- each channel key slot. Clients check both; palaverd only stores them.
ALTER TABLE users ADD COLUMN identity_binding bytea;
ALTER TABLE channel_keys ADD COLUMN signature bytea;
