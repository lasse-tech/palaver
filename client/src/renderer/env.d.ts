// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

/// <reference types="svelte" />
/// <reference types="vite/client" />

import type { Bridge } from "../shared/bridge";

declare global {
  interface Window {
    palaver: Bridge;
  }
}
