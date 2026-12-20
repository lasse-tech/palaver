-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Sessions minted by a device link (QR sign-in) remember the session that
-- approved the link: they cannot approve links themselves and share its budget
-- of failed password checks. No foreign key: the parent may end first.
ALTER TABLE sessions ADD COLUMN parent_hash bytea;
