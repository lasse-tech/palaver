// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Web client: npm run build:web → dist/web
// CSP: nginx header, deploy/palaver-server/palaver-web.conf
import { readFileSync } from "node:fs";
import path from "node:path";

import { svelte } from "@sveltejs/vite-plugin-svelte";
import { createLogger, defineConfig } from "vite";

import { emojiData } from "./vite-emoji.ts";

// Warnings fail the build.
const logger = createLogger();
const logWarn = logger.warn.bind(logger);
logger.warn = (msg, options) => {
  logWarn(msg, options);
  process.exitCode = 1;
};

const pkg = JSON.parse(readFileSync(path.join(import.meta.dirname, "package.json"), "utf8")) as { version: string };

export default defineConfig({
  root: "src/web",
  // relative: serves at / and under a path
  base: "./",
  customLogger: logger,
  plugins: [emojiData(), svelte({ configFile: path.join(import.meta.dirname, "svelte.config.js") })],
  define: { __PALAVER_VERSION__: JSON.stringify(pkg.version) },
  worker: { format: "es" },
  build: {
    outDir: "../../dist/web",
    emptyOutDir: true,
    // PLUGIN_TIMINGS check off
    rolldownOptions: { checks: { pluginTimings: false } },
    // top-level await, module workers
    target: ["chrome120", "firefox120", "safari16.4"],
    // livekit-client: 556 kB, lazy, not splittable
    chunkSizeWarningLimit: 600,
  },
});
