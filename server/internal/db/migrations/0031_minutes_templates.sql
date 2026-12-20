-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Templates for the minutes of a voice channel (#120): name and Markdown,
-- encrypted with the channel key like everything written there. author_id
-- has no foreign key: the ciphertext is bound to it (docs/e2ee.md).
CREATE TABLE minutes_templates (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    channel_id  bigint      NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    author_id   bigint      NOT NULL,
    key_version int         NOT NULL,
    body        bytea       NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX minutes_templates_channel_idx ON minutes_templates (channel_id, id);
