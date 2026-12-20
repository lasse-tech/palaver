-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The head template "classic" ("Bisher", the head before the templates) is
-- gone; servers that used it get "calm", the new default.
UPDATE server_profile SET header_template = 'calm' WHERE header_template = 'classic';
ALTER TABLE server_profile
    DROP CONSTRAINT server_profile_header_template_check,
    ALTER COLUMN header_template SET DEFAULT 'calm',
    ADD CONSTRAINT server_profile_header_template_check
        CHECK (header_template IN ('calm', 'fibonacci', 'seal', 'switcher', 'watermark'));
