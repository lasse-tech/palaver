-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Files attached to messages: images, videos, text and Markdown
-- (internal/attach). Unlike message text they are NOT end-to-end encrypted:
-- the server stores name and content in the clear (docs/e2ee.md).
-- A file is uploaded first (message_id NULL) and then claimed by the
-- message that carries it; unclaimed uploads are swept after an hour.
-- Deleting the message deletes its files.
CREATE TABLE attachments (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    channel_id  bigint      NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    uploader_id bigint      REFERENCES users (id) ON DELETE SET NULL,
    message_id  bigint      REFERENCES messages (id) ON DELETE CASCADE,
    name        text        NOT NULL,
    kind        text        NOT NULL CHECK (kind IN ('image', 'video', 'text', 'markdown')),
    type        text        NOT NULL,
    size        bigint      NOT NULL,
    -- Pixel size of images and videos as the uploading client measured it;
    -- only used to reserve room before the preview has loaded.
    width       int,
    height      int,
    data        bytea       NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- Uncompressed out-of-line storage, so that range requests (video seeking)
-- read only the slices they need with substring().
ALTER TABLE attachments ALTER COLUMN data SET STORAGE EXTERNAL;

CREATE INDEX attachments_message_idx ON attachments (message_id);
CREATE INDEX attachments_unclaimed_idx ON attachments (created_at) WHERE message_id IS NULL;

-- Permission attach_files (bit 8, internal/perm): every role that may write
-- may attach files, until an admin takes it away.
UPDATE roles SET permissions = permissions | 256 WHERE permissions & 8 <> 0;
