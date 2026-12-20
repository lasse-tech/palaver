-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Link previews of plain messages (landing channel). In encrypted channels
-- the preview travels inside the ciphertext and this stays NULL.
ALTER TABLE messages ADD COLUMN preview jsonb;
