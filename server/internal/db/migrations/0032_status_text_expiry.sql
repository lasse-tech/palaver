-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- A status line may clear itself (profile: "Statustext entfernen"); null: it stays.
ALTER TABLE users ADD COLUMN status_text_expires_at timestamptz;
