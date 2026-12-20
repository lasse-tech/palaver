-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Direct messages to oneself: a direct-message channel whose two member
-- columns name the same account (one per account, via the pair index).
ALTER TABLE direct_channels DROP CONSTRAINT direct_channels_check;
ALTER TABLE direct_channels ADD CONSTRAINT direct_channels_check CHECK (user_a <= user_b);
