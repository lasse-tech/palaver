-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- A reply points at the message it answers, in the same channel. The link is
-- metadata the server sees; the quoted text stays encrypted.
ALTER TABLE messages ADD COLUMN reply_to bigint REFERENCES messages (id) ON DELETE SET NULL;

-- Reactions. In encrypted channels the emoji is encrypted with the channel
-- key (key_version set), so the server cannot aggregate them; clients do.
-- In the landing channel body is the emoji as UTF-8. Adding or removing a
-- reaction gives its message a new revision, so polling clients see it.
CREATE TABLE message_reactions (
    id          bigserial PRIMARY KEY,
    message_id  bigint NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    user_id     bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key_version integer,
    body        bytea NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX message_reactions_message_idx ON message_reactions (message_id);

-- The same plain emoji once per user and message.
CREATE UNIQUE INDEX message_reactions_plain_idx ON message_reactions (message_id, user_id, body)
    WHERE key_version IS NULL;
