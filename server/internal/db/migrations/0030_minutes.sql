-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Minutes in a voice channel (#120): one shared Markdown document per
-- channel while it runs. The clients edit it with Yjs; the server keeps
-- only their updates, encrypted with the channel key, so latecomers get
-- the current state. Ending the minutes deletes them (the client posts
-- them to the channel as a file first).
CREATE TABLE minutes (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    channel_id bigint      NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    started_by bigint      REFERENCES users (id) ON DELETE SET NULL,
    started_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX minutes_channel_idx ON minutes (channel_id);

-- author_id has no foreign key: it is part of what the ciphertext is bound
-- to (docs/e2ee.md), so it must outlive the account.
CREATE TABLE minutes_updates (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    minutes_id  bigint      NOT NULL REFERENCES minutes (id) ON DELETE CASCADE,
    author_id   bigint      NOT NULL,
    key_version int         NOT NULL,
    body        bytea       NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX minutes_updates_minutes_idx ON minutes_updates (minutes_id, id);
