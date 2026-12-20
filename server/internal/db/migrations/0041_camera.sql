-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Permission camera (bit 9, internal/perm): every role that may share its
-- screen may turn on its camera, until an admin takes it away.
UPDATE roles SET permissions = permissions | 512 WHERE permissions & 64 <> 0;

-- Channels that deny sharing a screen deny the camera as well.
UPDATE channel_overrides SET deny = deny | 512 WHERE deny & 64 <> 0;
UPDATE channel_overrides SET allow = allow | 512 WHERE allow & 64 <> 0;

-- Guests (#170): the camera is granted per invite.
ALTER TABLE guest_invites ADD COLUMN camera boolean NOT NULL DEFAULT false;
ALTER TABLE guest_sessions ADD COLUMN camera boolean NOT NULL DEFAULT false;
