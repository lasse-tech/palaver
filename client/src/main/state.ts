// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Desktop state in userData/state.json: window size, maximized, last folders.

import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";

import { app, type BrowserWindow, screen } from "electron";

interface WindowState {
  width: number;
  height: number;
  maximized: boolean;
}

interface State {
  window?: WindowState;
  /** Last attach folder. */
  openDir?: string;
  /** Last save folder. */
  saveDir?: string;
}

const file = (): string => path.join(app.getPath("userData"), "state.json");

let state: State | null = null;

/** Stored size (also legacy `bounds`). */
function sizeOf(v: unknown): { width: number; height: number } | null {
  if (typeof v !== "object" || v === null) return null;
  const r = v as Record<string, unknown>;
  const size = typeof r.bounds === "object" && r.bounds !== null ? (r.bounds as Record<string, unknown>) : r;
  const { width, height } = size;
  return typeof width === "number" && typeof height === "number" && width > 0 && height > 0
    ? { width, height }
    : null;
}

function load(): State {
  if (state) return state;
  state = {};
  try {
    const raw: unknown = JSON.parse(readFileSync(file(), "utf8"));
    if (typeof raw === "object" && raw !== null) {
      const r = raw as Record<string, unknown>;
      const size = sizeOf(r.window);
      if (size) state.window = { ...size, maximized: (r.window as Record<string, unknown>).maximized === true };
      if (typeof r.openDir === "string") state.openDir = r.openDir;
      if (typeof r.saveDir === "string") state.saveDir = r.saveDir;
    }
  } catch {
    // missing or unreadable
  }
  return state;
}

function save(): void {
  try {
    writeFileSync(file(), JSON.stringify(load()), { mode: 0o600 });
  } catch (err) {
    console.warn("save state", err);
  }
}

/** Saved window size, capped to the primary work area. */
export function windowSize(defaults: { width: number; height: number }): {
  width: number;
  height: number;
  maximized: boolean;
} {
  const w = load().window;
  if (!w) return { ...defaults, maximized: false };
  const area = screen.getPrimaryDisplay().workArea;
  return { width: Math.min(w.width, area.width), height: Math.min(w.height, area.height), maximized: w.maximized };
}

/** Records window size on resize and (un)maximize, unless skip(). */
export function trackWindow(win: BrowserWindow, skip: () => boolean): void {
  let timer: NodeJS.Timeout | undefined;
  const record = (): void => {
    if (win.isDestroyed() || win.isMinimized() || win.isFullScreen() || skip()) return;
    const { width, height } = win.getNormalBounds();
    load().window = { width, height, maximized: win.isMaximized() };
    save();
  };
  const later = (): void => {
    clearTimeout(timer);
    timer = setTimeout(record, 500);
  };
  win.on("resize", later);
  win.on("maximize", record);
  win.on("unmaximize", record);
  win.on("close", () => {
    clearTimeout(timer);
    record();
  });
}

/** Attach folder: last used, else pictures. */
export function openDir(): string {
  return load().openDir ?? app.getPath("pictures");
}

/** Save folder: last used, else downloads. */
export function saveDir(): string {
  return load().saveDir ?? app.getPath("downloads");
}

export function rememberOpenDir(dir: string): void {
  load().openDir = dir;
  save();
}

export function rememberSaveDir(dir: string): void {
  load().saveDir = dir;
  save();
}
