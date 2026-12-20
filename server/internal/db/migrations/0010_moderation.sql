-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Banned accounts cannot sign in; their sessions are gone and they are
-- left out of the member list and of channel keys. An admin can lift it.
ALTER TABLE users ADD COLUMN banned_at timestamptz;

-- The role new members get (invites without a role, approvals). Exactly
-- one; it cannot be deleted. Until now that was the role named "Mitglied",
-- which admins may rename from now on.
ALTER TABLE roles ADD COLUMN is_default boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX roles_one_default_idx ON roles (is_default) WHERE is_default;
UPDATE roles SET is_default = true WHERE name = 'Mitglied';
