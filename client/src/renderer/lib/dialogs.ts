// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { Channel, ChannelKind } from "./api";

/** Create form for a kind, or channel delete confirmation. */
export type ChannelDialog = { kind: "create"; channelKind: ChannelKind } | { kind: "delete"; channel: Channel };
