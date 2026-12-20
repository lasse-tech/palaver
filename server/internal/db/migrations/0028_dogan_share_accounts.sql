-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The number of accounts joins the released counts (0027): switched off,
-- palaverd sends neither it nor the accounts waiting for approval.
ALTER TABLE dogan_link
    ADD COLUMN share_accounts boolean NOT NULL DEFAULT true;
