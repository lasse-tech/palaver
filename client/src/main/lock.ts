// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Screen lock state; Linux: screen saver D-Bus interfaces.

import { execFile } from "node:child_process";

import { powerMonitor } from "electron";

/** Screen saver D-Bus services with GetActive(). */
const screenSavers = [
  { dest: "org.cinnamon.ScreenSaver", path: "/org/cinnamon/ScreenSaver" },
  { dest: "org.gnome.ScreenSaver", path: "/org/gnome/ScreenSaver" },
  { dest: "org.mate.ScreenSaver", path: "/org/mate/ScreenSaver" },
  { dest: "org.freedesktop.ScreenSaver", path: "/org/freedesktop/ScreenSaver" },
];

function active(dest: string, path: string): Promise<boolean> {
  return new Promise((resolve) => {
    execFile(
      "gdbus",
      ["call", "--session", "--dest", dest, "--object-path", path, "--method", `${dest}.GetActive`],
      { timeout: 1500 },
      (err, stdout) => {
        resolve(!err && /\(true,?\)/.test(stdout));
      },
    );
  });
}

export async function screenLocked(): Promise<boolean> {
  if (powerMonitor.getSystemIdleState(1) === "locked") return true;
  if (process.platform !== "linux") return false;
  const answers = await Promise.all(screenSavers.map((s) => active(s.dest, s.path)));
  return answers.some(Boolean);
}
