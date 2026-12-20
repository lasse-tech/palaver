// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Current game (Linux) from own /proc entries: Blizzard executable, then Steam (SteamAppId), then Lutris (GAME_NAME).

import { readdir, readFile, stat } from "node:fs/promises";
import os from "node:os";
import path from "node:path";

/** Blizzard executables (lower case) and their games. */
const blizzardGames: Record<string, string> = {
  "wow.exe": "World of Warcraft",
  "wow-64.exe": "World of Warcraft",
  "wowt.exe": "World of Warcraft PTR",
  "wowb.exe": "World of Warcraft Beta",
  "wowclassic.exe": "World of Warcraft Classic",
  "wowclassict.exe": "World of Warcraft Classic PTR",
  "overwatch.exe": "Overwatch 2",
  "diablo iv.exe": "Diablo IV",
  "diablo iii64.exe": "Diablo III",
  "diablo iii.exe": "Diablo III",
  "d2r.exe": "Diablo II: Resurrected",
  "diablo immortal.exe": "Diablo Immortal",
  "hearthstone.exe": "Hearthstone",
  "heroesofthestorm_x64.exe": "Heroes of the Storm",
  "sc2_x64.exe": "StarCraft II",
  "sc2.exe": "StarCraft II",
  "starcraft.exe": "StarCraft: Remastered",
  "warcraft iii.exe": "Warcraft III: Reforged",
};

/** Launchers, not games. */
const launchers = /^(battle\.?net|steam|lutris)$/i;

/** Steam tools, not games. */
const steamTools = /^(proton\b|steam linux runtime|steamworks common redistributables)/i;

/** Max name length (server limit). */
const maxName = 128;

/** Steam app names by id. */
const steamNames = new Map<string, string>();

/** The game running now, or null. */
export async function currentGame(): Promise<string | null> {
  if (process.platform !== "linux") return null;
  const uid = process.getuid?.();
  let blizzard: string | null = null;
  let steam: string | null = null;
  let lutris: string | null = null;
  const pids = (await readdir("/proc").catch(() => [])).filter((e) => /^\d+$/.test(e) && e !== String(process.pid));
  for (const pid of pids) {
    const dir = `/proc/${pid}`;
    try {
      if ((await stat(dir)).uid !== uid) continue;
      const cmdline = await readFile(`${dir}/cmdline`, "latin1");
      const exe = (cmdline.split("\0")[0] ?? "").split(/[\\/]/).pop()?.toLowerCase() ?? "";
      const game = blizzardGames[exe];
      if (game) {
        blizzard = game;
        break;
      }
      if (steam && lutris) continue;
      const env = environ(await readFile(`${dir}/environ`, "utf8"));
      const appId = env.get("SteamAppId");
      if (!steam && appId && appId !== "0") steam = await steamName(appId);
      const name = env.get("GAME_NAME");
      if (!lutris && name && env.has("LUTRIS_GAME_UUID") && !launchers.test(name.trim())) lutris = name;
    } catch {
      // gone or unreadable
    }
  }
  return clean(blizzard ?? steam ?? lutris);
}

/** A process environment (NUL-separated KEY=value). */
function environ(raw: string): Map<string, string> {
  const env = new Map<string, string>();
  for (const entry of raw.split("\0")) {
    const eq = entry.indexOf("=");
    if (eq > 0) env.set(entry.slice(0, eq), entry.slice(eq + 1));
  }
  return env;
}

/** Steam app name from its manifest; null for tools and unknown apps. */
async function steamName(appId: string): Promise<string | null> {
  if (!/^\d{1,10}$/.test(appId)) return null;
  const known = steamNames.get(appId);
  if (known !== undefined) return known;
  for (const library of await steamLibraries()) {
    const manifest = await readFile(path.join(library, "steamapps", `appmanifest_${appId}.acf`), "utf8").catch(() => null);
    const name = manifest && vdfValue(manifest, "name");
    if (name) {
      steamNames.set(appId, name);
      return steamTools.test(name) ? null : name;
    }
  }
  return null;
}

/** Steam library folders, incl. libraryfolders.vdf entries. */
async function steamLibraries(): Promise<string[]> {
  const home = os.homedir();
  const roots = [
    path.join(home, ".local/share/Steam"),
    path.join(home, ".steam/steam"),
    path.join(home, ".var/app/com.valvesoftware.Steam/.local/share/Steam"),
  ];
  const libraries = new Set<string>();
  for (const root of roots) {
    const folders = await readFile(path.join(root, "steamapps/libraryfolders.vdf"), "utf8").catch(() => null);
    if (folders === null) continue;
    libraries.add(root);
    for (const m of folders.matchAll(/"path"\s+"((?:[^"\\]|\\.)*)"/g)) libraries.add(unquote(m[1] ?? ""));
  }
  return [...libraries];
}

/** First value of a key in Valve KeyValues text. */
function vdfValue(text: string, key: string): string | null {
  const m = new RegExp(`"${key}"\\s+"((?:[^"\\\\]|\\\\.)*)"`).exec(text);
  return m ? unquote(m[1] ?? "") : null;
}

function unquote(value: string): string {
  return value.replace(/\\(.)/g, "$1");
}

/** Single line, no control chars, max maxName; null if empty. */
function clean(name: string | null): string | null {
  const full = (name ?? "").replace(/\p{Cc}/gu, " ").trim();
  // Truncate without a trailing lone high surrogate.
  const line = full.length > maxName ? full.slice(0, maxName).replace(/[\uD800-\uDBFF]$/, "") : full;
  return line === "" ? null : line;
}
