-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- The server's name, set by an admin; shown where the app name stood.
CREATE TABLE server_profile (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    name      text    NOT NULL
);

INSERT INTO server_profile (name) VALUES ('Palaver');
