// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Bridge before renderer (dynamic import).
import "./install";

await import("../renderer/main");
