// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Xbox renderer: npm run build:xbox → dist/xbox, packed into the UWP app (xbox/Palaver.Xbox.csproj).
// The web client's build with its own entry (src/xbox: bridge for any server, controller).
import { mergeConfig } from "vite";

import web from "./vite.web.config.ts";

// No dots in chunk names: the package's resource indexer reads "livekit-client.esm-…js" as a resource
// qualifier and warns (PRI249).
const flat = (dir: string) => (chunk: { name: string }) => `${dir}/${chunk.name.replaceAll(".", "_")}-[hash].js`;

export default mergeConfig(web, {
  root: "src/xbox",
  build: {
    outDir: "../../dist/xbox",
    rolldownOptions: { output: { chunkFileNames: flat("assets"), entryFileNames: flat("assets") } },
  },
  worker: { rolldownOptions: { output: { entryFileNames: flat("assets") } } },
});
