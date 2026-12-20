// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
// @ts-check
//
// resources/tray-src/ → resources/tray/ (`make tray-icons`, needs rsvg-convert)
//   palaver-<status>[-unread].png (+ @1.25x, @1.5x, @2x): Linux, Windows
//   palaver-<status>[-unread]Template.png (+ @2x): macOS, copied
import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync } from "node:fs";
import path from "node:path";

const root = path.join(import.meta.dirname, "..", "resources");
const src = path.join(root, "tray-src");
const out = path.join(root, "tray");
mkdirSync(out, { recursive: true });

/** Client status → design-system status. */
const statuses = { plain: "plain", online: "online", idle: "idle", dnd: "dnd", invisible: "offline" };
/** Pixel size of each scale; 16 px is 1×. */
const scales = [
  { px: 16, suffix: "" },
  { px: 20, suffix: "@1.25x" },
  { px: 24, suffix: "@1.5x" },
  { px: 32, suffix: "@2x" },
];

for (const [status, design] of Object.entries(statuses)) {
  for (const unread of ["", "-unread"]) {
    const name = `palaver-${status}${unread}`;
    const from = `palaver-tray-${design}${unread}`;
    for (const { px, suffix } of scales) {
      execFileSync("rsvg-convert", [
        "-w", String(px), "-h", String(px),
        "-o", path.join(out, `${name}${suffix}.png`),
        path.join(src, `${from}-${String(px)}.svg`),
      ]);
    }
    copyFileSync(path.join(src, `${from}Template.png`), path.join(out, `${name}Template.png`));
    copyFileSync(path.join(src, `${from}Template@2x.png`), path.join(out, `${name}Template@2x.png`));
  }
}
console.log(`tray icons written to ${out}`);
