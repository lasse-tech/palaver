-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Message of the day per text channel, set by admins. Encrypted with the
-- channel key like a message (key_version set), plain in the landing
-- channel. Every change takes a new revision; members who have not seen
-- the current one get it shown when they open the channel.
CREATE SEQUENCE motd_rev;

CREATE TABLE channel_motd (
    channel_id  bigint PRIMARY KEY REFERENCES channels (id) ON DELETE CASCADE,
    rev         bigint NOT NULL DEFAULT nextval('motd_rev'),
    author_id   bigint REFERENCES users (id) ON DELETE SET NULL,
    key_version integer,
    body        bytea NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- The newest revision each member has seen, per channel.
CREATE TABLE motd_seen (
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    channel_id bigint NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    rev        bigint NOT NULL,
    PRIMARY KEY (user_id, channel_id)
);
