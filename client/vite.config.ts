// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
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

export default defineConfig({
  root: "src/renderer",
  base: "./",
  customLogger: logger,
  plugins: [emojiData(), svelte({ configFile: path.join(import.meta.dirname, "svelte.config.js") })],
  build: {
    outDir: "../../dist/renderer",
    emptyOutDir: true,
    target: "chrome140",
    // PLUGIN_TIMINGS check off (Lars, 2026-09-25).
    rolldownOptions: { checks: { pluginTimings: false } },
    // kB; livekit-client is 556 kB (Lars, 2026-09-23).
    chunkSizeWarningLimit: 600,
  },
});
