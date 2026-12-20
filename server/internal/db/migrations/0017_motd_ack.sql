-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- How a message of the day goes away for a member: false, it counts as seen
-- once shown (as before); true, it keeps coming back until the member
-- confirms having read it. Chosen by the admin who sets it.
ALTER TABLE channel_motd ADD COLUMN require_ack boolean NOT NULL DEFAULT false;
