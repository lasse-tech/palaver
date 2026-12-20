-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
-- SPDX-License-Identifier: AGPL-3.0-or-later

-- Per channel and role: permission flags taken away (deny) or granted
-- (allow) in this channel only. Bits as in roles.permissions; only the
-- channel flags count (see perm.ChannelFlags). For a member, the denies of
-- all their roles apply first, then the allows (an allow beats a deny);
-- admins are not affected.
CREATE TABLE channel_overrides (
    channel_id bigint NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    role_id    bigint NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    allow      bigint NOT NULL DEFAULT 0,
    deny       bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (channel_id, role_id),
    CHECK (allow & deny = 0)
);

CREATE INDEX channel_overrides_role_idx ON channel_overrides (role_id);
