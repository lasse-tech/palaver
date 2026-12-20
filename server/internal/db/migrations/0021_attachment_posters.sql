-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- A still picture of a video (JPEG or WebP, attach.CheckPoster), shown in
-- the message before the video is started. The uploading client draws it
-- and sends it after the video, while the upload waits for its message;
-- NULL for other files, for videos the client could not draw, and for
-- videos uploaded before this migration.
ALTER TABLE attachments ADD COLUMN poster bytea;
