// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Detects an update installed over the running build (checked every minute).

import { spawn } from "node:child_process";
import { existsSync, readdirSync, readFileSync, readlinkSync } from "node:fs";
import { stat } from "node:fs/promises";
import { homedir } from "node:os";
import path from "node:path";

import { app } from "electron";

const checkEveryMs = 60_000;

/** AppImage this process runs from: $APPIMAGE, else via /proc/self/mountinfo and /proc/<pid>/exe. */
function appImage(): string | undefined {
  if (process.env.APPIMAGE) return process.env.APPIMAGE;
  if (process.platform !== "linux") return undefined;
  try {
    const mountPoint = path.dirname(process.execPath);
    const line = readFileSync("/proc/self/mountinfo", "utf8")
      .split("\n")
      .find((l) => l.split(" ")[4] === mountPoint);
    const fsType = line?.split(" - ")[1]?.split(" ")[0];
    if (!fsType?.startsWith("fuse.")) return undefined;
    const name = fsType.slice("fuse.".length);
    for (const pid of readdirSync("/proc")) {
      if (!/^\d+$/.test(pid)) continue;
      try {
        const exe = readlinkSync(`/proc/${pid}/exe`);
        if (path.basename(exe) === name) return exe;
      } catch {
        // another user's process, or gone
      }
    }
  } catch (err) {
    console.warn("find AppImage", err);
  }
  return undefined;
}

/** AppImage path, looked up once. */
const image = appImage();

/** Installed file: the AppImage, else the executable. */
function installed(): string {
  return image ?? process.execPath;
}

async function fingerprint(): Promise<string | null> {
  try {
    const s = await stat(installed());
    return `${String(s.size)}:${String(s.mtimeMs)}`;
  } catch {
    return null; // being replaced
  }
}

/** Calls onUpdate once the installed file changed (packaged builds only). */
export function watchForUpdate(onUpdate: () => void): void {
  // Not for Store installs.
  if (!app.isPackaged || process.windowsStore) return;
  void fingerprint().then((start) => {
    if (start === null) return;
    const timer = setInterval(() => {
      void fingerprint().then((now) => {
        if (now === null || now === start) return;
        clearInterval(timer);
        onUpdate();
      });
    }, checkEveryMs);
  });
}

/** Starts the installed version once this one has quit. */
export function relaunchInstalled(): void {
  if (!image) {
    app.relaunch();
    return;
  }
  // AppImage: detached shell closes inherited fds > 2 (bash), waits, then starts the AppImage.
  const bash = existsSync("/bin/bash");
  const script = [
    ...(bash ? ['for f in /proc/$$/fd/*; do n=${f##*/}; if (( n > 2 )); then eval "exec $n>&-"; fi; done'] : []),
    "sleep 1",
    'exec "$0" "$@"',
  ].join("; ");
  const child = spawn(bash ? "/bin/bash" : "/bin/sh", ["-c", script, image, ...process.argv.slice(1)], {
    detached: true,
    stdio: "ignore",
    cwd: homedir(),
  });
  child.unref();
}
