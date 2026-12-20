// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Bundles main (ESM), preload (CJS), palaver-bot and palaver-seed; warnings fail the build.
import { copyFile, cp, mkdir } from "node:fs/promises";

import { build } from "esbuild";

const common = {
  bundle: true,
  platform: "node",
  target: "node22",
  // Native modules, loaded from node_modules.
  external: ["electron", "uiohook-napi", "@vencord/venmic"],
  logLevel: "warning",
};

const results = await Promise.all([
  build({ ...common, entryPoints: ["src/main/main.ts"], format: "esm", outfile: "dist/main/main.mjs" }),
  build({ ...common, entryPoints: ["src/main/preload.ts"], format: "cjs", outfile: "dist/main/preload.cjs" }),
  build({
    ...common,
    entryPoints: ["src/bot/main.ts"],
    format: "esm",
    outfile: "dist/bot/palaver-bot.mjs",
    banner: { js: "#!/usr/bin/env node" },
  }),
  // Screenshot demo (palaver-seed); LiveKit Node SDK external.
  build({
    ...common,
    entryPoints: ["src/seed/main.ts"],
    format: "esm",
    outfile: "dist/seed/palaver-seed.mjs",
    external: [...common.external, "@livekit/rtc-node"],
  }),
]);

const warnings = results.reduce((n, r) => n + r.warnings.length, 0);
// Window and tray icons, font licence texts.
await mkdir("dist/licenses", { recursive: true });
await copyFile("resources/icon.png", "dist/icon.png");
await cp("resources/tray", "dist/tray", { recursive: true });
const fonts = [
  { pkg: "@fontsource/inter", name: "Inter" },
  { pkg: "@fontsource/jetbrains-mono", name: "JetBrains-Mono" },
];
for (const { pkg, name } of fonts) {
  await copyFile(`node_modules/${pkg}/LICENSE`, `dist/licenses/OFL-${name}.txt`);
}

if (warnings > 0) {
  console.error(`build-main: ${String(warnings)} warning(s) – treated as errors`);
  process.exit(1);
}
