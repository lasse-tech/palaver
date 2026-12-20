-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Direct messages: a text channel of exactly two members. Roles and channel
-- overrides do not apply to it; only the two see it (admins included: they
-- do not see others' direct messages). One channel per pair; user_a is the
-- smaller id. A removed account leaves NULL behind, and the other member
-- keeps reading the conversation.
ALTER TABLE channels ADD COLUMN direct boolean NOT NULL DEFAULT false;
ALTER TABLE channels ADD CONSTRAINT channels_direct_is_text CHECK (NOT direct OR (kind = 'text' AND NOT landing));

CREATE TABLE direct_channels (
    channel_id bigint PRIMARY KEY REFERENCES channels (id) ON DELETE CASCADE,
    user_a     bigint REFERENCES users (id) ON DELETE SET NULL,
    user_b     bigint REFERENCES users (id) ON DELETE SET NULL,
    CHECK (user_a < user_b)
);

CREATE UNIQUE INDEX direct_channels_pair_idx ON direct_channels (user_a, user_b);
CREATE INDEX direct_channels_user_b_idx ON direct_channels (user_b);
