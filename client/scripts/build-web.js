// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Copies licence texts (fonts: OFL-1.1, @noble/hashes: MIT) into dist/web, or the directory given (dist/xbox).
import { copyFile, mkdir } from "node:fs/promises";

const out = process.argv[2] ?? "dist/web";
await mkdir(`${out}/licenses`, { recursive: true });
const files = [
  { from: "node_modules/@fontsource/inter/LICENSE", to: "OFL-Inter.txt" },
  { from: "node_modules/@fontsource/jetbrains-mono/LICENSE", to: "OFL-JetBrains-Mono.txt" },
  { from: "node_modules/@noble/hashes/LICENSE", to: "MIT-noble-hashes.txt" },
];
for (const { from, to } of files) {
  await copyFile(from, `${out}/licenses/${to}`);
}
