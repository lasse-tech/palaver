-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Invites carry the authority of the admin who made them (#172): an id for
-- listing and revoking, and they go with their creator's account. Rows whose
-- creator is already gone stay as created_by NULL (like command-line invites).
ALTER TABLE invites ADD COLUMN id bigint GENERATED ALWAYS AS IDENTITY UNIQUE;
ALTER TABLE invites DROP CONSTRAINT invites_created_by_fkey,
    ADD CONSTRAINT invites_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE CASCADE;

ALTER TABLE guest_invites ADD COLUMN id bigint GENERATED ALWAYS AS IDENTITY UNIQUE;
ALTER TABLE guest_invites DROP CONSTRAINT guest_invites_created_by_fkey,
    ADD CONSTRAINT guest_invites_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE CASCADE;

-- The invite that admitted a guest: a kick uses it up, revoking it ends the session.
ALTER TABLE guest_sessions ADD COLUMN invite_id bigint REFERENCES guest_invites (id) ON DELETE CASCADE;
