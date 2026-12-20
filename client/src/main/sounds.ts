// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Event sounds via the system player (docs/sounds.md): paplay (Linux), afplay (macOS); stored as WAV by server, event
// and version.

import { execFile, spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { access, mkdir, readdir, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { promisify } from "node:util";

import { app } from "electron";

const run = promisify(execFile);

const player = process.platform === "linux" ? "paplay" : process.platform === "darwin" ? "/usr/bin/afplay" : null;

/** Whether the player exists, checked once. */
let usable: Promise<boolean> | null = null;

function available(): Promise<boolean> {
  usable ??= (async () => {
    if (!player) return false;
    try {
      if (process.platform === "linux") await run(player, ["--version"]);
      else await access(player);
      return true;
    } catch (err) {
      console.warn("sounds: no system player, the app plays them itself:", String(err));
      return false;
    }
  })();
  return usable;
}

function dir(): string {
  return path.join(app.getPath("userData"), "sounds");
}

/** A server's folder: versions are counted per server, so one server's sound never plays for another's event. */
function serverDir(server: string): string {
  return path.join(dir(), createHash("sha256").update(server).digest("hex").slice(0, 32));
}

/** WAV path for server, event and version; null if invalid. */
function file(server: string, event: string, version: number): string | null {
  if (!/^[a-z]+(-[a-z]+)*$/.test(event) || !Number.isSafeInteger(version) || version < 0) return null;
  return path.join(serverDir(server), `${event}.${String(version)}.wav`);
}

/** Stores a decoded sound, removes older versions; false without a system player. */
export async function storeSound(server: string, event: string, version: number, wav: Uint8Array): Promise<boolean> {
  const target = file(server, event, version);
  if (!target || !(await available())) return false;
  const folder = serverDir(server);
  await mkdir(folder, { recursive: true });
  await writeFile(target, wav);
  for (const name of await readdir(folder)) {
    if (name.startsWith(`${event}.`) && path.join(folder, name) !== target) await rm(path.join(folder, name), { force: true });
  }
  // Before 0.3.3 all servers shared the top folder.
  for (const entry of await readdir(dir(), { withFileTypes: true })) {
    if (entry.isFile() && entry.name.endsWith(".wav")) await rm(path.join(dir(), entry.name), { force: true });
  }
  return true;
}

/** PulseAudio sink name by description (device label). */
async function sinkByLabel(label: string): Promise<string | null> {
  try {
    const { stdout } = await run("pactl", ["-f", "json", "list", "sinks"]);
    const sinks = JSON.parse(stdout) as { name?: string; description?: string }[];
    return sinks.find((s) => s.description === label)?.name ?? null;
  } catch {
    return null;
  }
}

/** Plays a stored sound; resolves when ended, false if not played. volume 0–1; output: device label, null: default. */
export async function playSound(
  server: string,
  event: string,
  version: number,
  volume: number,
  output: string | null,
): Promise<boolean> {
  const source = file(server, event, version);
  if (!source || !player || !(await available())) return false;
  try {
    await access(source);
  } catch {
    return false;
  }
  const level = Math.min(1, Math.max(0, volume));
  let args: string[];
  if (process.platform === "linux") {
    args = [`--volume=${String(Math.round(level * 65536))}`];
    if (output !== null) {
      const sink = await sinkByLabel(output);
      // Unknown sink: renderer plays.
      if (!sink) return false;
      args.push(`--device=${sink}`);
    }
  } else {
    // afplay: default output only.
    if (output !== null) return false;
    args = ["-v", String(level)];
  }
  args.push(source);
  return new Promise((resolve) => {
    const child = spawn(player, args, { stdio: "ignore" });
    child.on("error", (err) => {
      console.warn("sounds:", String(err));
      resolve(false);
    });
    child.on("exit", (code) => {
      resolve(code === 0);
    });
  });
}
