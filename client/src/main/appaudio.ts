// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Linux screen share audio of one process via venmic into the "vencord-screen-share" virtual microphone; Palaver excluded.

import { execFile } from "node:child_process";
import { createRequire } from "node:module";
import path from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

import { app } from "electron";

import type { AppAudioSource, AppAudioStatus } from "../shared/bridge";

type Node = Record<string, string>;

interface PatchBay {
  list(props?: string[]): Node[];
  link(data: {
    include?: Node[];
    exclude?: Node[];
    ignore_devices?: boolean;
    only_speakers?: boolean;
    only_default_speakers?: boolean;
  }): boolean;
  unlink(): void;
}

interface Venmic {
  PatchBay: { new (): PatchBay; hasPipeWire(): boolean };
}

let venmic: Venmic | null | undefined;
let patchbay: PatchBay | null = null;
/** Patchbay creation time. */
let madeAt = 0;
/** Reason app audio is unavailable. */
let problem: string | null = null;

/** venmic, loaded once; null if unusable. */
function load(): Venmic | null {
  if (venmic !== undefined) return venmic;
  venmic = null;
  if (process.platform !== "linux") {
    problem = "platform";
    return null;
  }
  try {
    const mod = createRequire(import.meta.url)("@vencord/venmic") as Venmic;
    if (mod.PatchBay.hasPipeWire()) venmic = mod;
    else problem = "no PipeWire server reachable";
  } catch (err) {
    problem = `venmic could not be loaded: ${String(err)}`;
  }
  if (problem) console.warn("app audio:", problem);
  return venmic;
}

function bay(): PatchBay | null {
  const v = load();
  if (!v) return null;
  if (!patchbay) {
    try {
      patchbay = new v.PatchBay();
      madeAt = Date.now();
    } catch (err) {
      problem = `PipeWire patchbay failed: ${String(err)}`;
      console.warn("app audio:", problem);
      venmic = null;
      return null;
    }
  }
  return patchbay;
}

/** Waits until a new patchbay has learned the nodes. */
async function settled(): Promise<void> {
  const left = 600 - (Date.now() - madeAt);
  if (left > 0) await sleep(left);
}

/** App audio availability and problem; creates the patchbay. */
export function appAudioStatus(): AppAudioStatus {
  const ok = bay() !== null;
  return { available: ok, problem: ok ? null : problem };
}

/** Palaver's own pids. */
function ownPids(): Set<string> {
  const pids = new Set(app.getAppMetrics().map((m) => String(m.pid)));
  pids.add(String(process.pid));
  return pids;
}

/** Whether a node belongs to any Palaver instance. */
function isPalaver(n: Node): boolean {
  const own = path.basename(process.execPath).toLowerCase();
  const binary = (n["application.process.binary"] ?? "").toLowerCase();
  const name = (n["application.name"] ?? "").toLowerCase();
  return binary === own || binary === "palaver" || name === "palaver" || name === app.getName().toLowerCase();
}

/** Programs playing sound, one per process, without Palaver. */
export async function appAudioSources(): Promise<AppAudioSource[]> {
  const b = bay();
  if (!b) return [];
  await settled();
  const own = ownPids();
  const seen = new Map<number, AppAudioSource>();
  const props = ["application.name", "application.process.id", "application.process.binary", "node.name", "media.class"];
  for (const n of b.list(props)) {
    const pid = Number(n["application.process.id"]);
    if (!Number.isSafeInteger(pid) || pid <= 0 || own.has(String(pid)) || seen.has(pid) || isPalaver(n)) continue;
    if (n["media.class"] && n["media.class"] !== "Stream/Output/Audio") continue;
    // The first name that is set and not empty.
    const name =
      [n["application.name"], n["application.process.binary"], n["node.name"]].find((v) => v !== undefined && v !== "") ??
      String(pid);
    seen.set(pid, { pid, name, binary: n["application.process.binary"] ?? "" });
  }
  return [...seen.values()].sort((a, b) => a.name.localeCompare(b.name));
}

/** Pid of a shared X11 window (_NET_WM_PID); null otherwise. */
export function windowPid(sourceId: string): Promise<number | null> {
  const xid = /^window:(\d+):/.exec(sourceId)?.[1];
  if (process.platform !== "linux" || !xid || !process.env.DISPLAY) return Promise.resolve(null);
  return new Promise((resolve) => {
    execFile("xprop", ["-id", xid, "_NET_WM_PID"], { timeout: 2000 }, (err, stdout) => {
      const pid = err ? NaN : Number(/=\s*(\d+)/.exec(stdout)?.[1]);
      resolve(Number.isSafeInteger(pid) && pid > 0 ? pid : null);
    });
  });
}

/** Links one process's output into the virtual microphone; false if not possible. */
export async function startAppAudio(pid: number): Promise<boolean> {
  const b = bay();
  const own = ownPids();
  if (!b || !Number.isSafeInteger(pid) || pid <= 0 || own.has(String(pid))) return false;
  await settled();
  if (b.list().some((n) => n["application.process.id"] === String(pid) && isPalaver(n))) return false;
  b.unlink();
  return b.link({
    include: [{ "application.process.id": String(pid) }],
    exclude: [
      ...[...own].map((p) => ({ "application.process.id": p })),
      { "application.name": "Palaver" },
      { "application.process.binary": path.basename(process.execPath) },
    ],
    // No capture devices.
    ignore_devices: true,
    // Any output sink.
    only_speakers: false,
    only_default_speakers: false,
  });
}

export function stopAppAudio(): void {
  patchbay?.unlink();
}
