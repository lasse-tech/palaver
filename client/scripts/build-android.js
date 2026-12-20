// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Android assets besides the renderer: bridge.js (src/android/bridge.ts) and font licences; warnings fail.
import { copyFile, mkdir } from "node:fs/promises";

import { build } from "esbuild";

const result = await build({
  entryPoints: ["src/android/bridge.ts"],
  bundle: true,
  format: "iife",
  // MainActivity appends `palaverAndroid.install(config)`.
  globalName: "palaverAndroid",
  platform: "browser",
  target: "chrome140",
  outfile: "dist/android/bridge.js",
  logLevel: "warning",
});

// OFL-1.1 licence texts.
await mkdir("dist/android/licenses", { recursive: true });
const fonts = [
  { pkg: "@fontsource/inter", name: "Inter" },
  { pkg: "@fontsource/jetbrains-mono", name: "JetBrains-Mono" },
];
for (const { pkg, name } of fonts) {
  await copyFile(`node_modules/${pkg}/LICENSE`, `dist/android/licenses/OFL-${name}.txt`);
}

if (result.warnings.length > 0) {
  console.error(`build-android: ${String(result.warnings.length)} warning(s) – treated as errors`);
  process.exit(1);
}
