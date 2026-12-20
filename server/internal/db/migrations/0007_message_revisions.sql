-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Every insert, edit and deletion of a message takes the next revision, so
-- clients fetch "everything that changed since revision R" with one query.
CREATE SEQUENCE message_rev;

ALTER TABLE messages ADD COLUMN rev bigint NOT NULL DEFAULT nextval('message_rev');
ALTER TABLE messages ADD COLUMN edited_at timestamptz;
ALTER TABLE messages ADD COLUMN deleted_at timestamptz;

CREATE INDEX messages_channel_rev_idx ON messages (channel_id, rev);

-- How far each user has read each channel.
CREATE TABLE read_markers (
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    channel_id bigint NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    message_id bigint NOT NULL,
    PRIMARY KEY (user_id, channel_id)
);
