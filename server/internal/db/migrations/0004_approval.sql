-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Registration without an invite: such accounts wait for an admin
-- (approved_at IS NULL) and meanwhile only see the landing channel.
ALTER TABLE users ADD COLUMN approved_at timestamptz;
UPDATE users SET approved_at = created_at;

-- Where a user was last; the client opens it again.
ALTER TABLE users ADD COLUMN last_channel_id bigint REFERENCES channels (id) ON DELETE SET NULL;

-- The landing channel: where new accounts arrive, and the only one pending
-- accounts can read. Exactly one text channel, which cannot be deleted.
ALTER TABLE channels ADD COLUMN landing boolean NOT NULL DEFAULT false;
ALTER TABLE channels ADD CONSTRAINT channels_landing_is_text CHECK (NOT landing OR kind = 'text');
CREATE UNIQUE INDEX channels_one_landing_idx ON channels (landing) WHERE landing;

-- Use an existing text channel "Allgemein", else create it. The name is
-- shown in the UI like the seed role names.
INSERT INTO channels (kind, name, position)
SELECT 'text', 'Allgemein', 0
WHERE NOT EXISTS (SELECT 1 FROM channels WHERE kind = 'text' AND name = 'Allgemein');
UPDATE channels SET landing = true
WHERE id = (SELECT min(id) FROM channels WHERE kind = 'text' AND name = 'Allgemein');
