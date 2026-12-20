// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Tray icon with status badge and menu; texts and state from the renderer (Bridge.setTray).

import { execFile } from "node:child_process";
import path from "node:path";

import { type BrowserWindow, Menu, type MenuItemConstructorOptions, nativeImage, type Rectangle, Tray } from "electron";

import type { TrayAction, TrayState } from "../shared/bridge";

let tray: Tray | null = null;
let lastMenu = "";
let lastIcon = "";

const iconDir = (): string => path.join(import.meta.dirname, "../tray");

/** Badges with an icon file; anything else from the renderer is plain. */
const badges = new Set(["online", "idle", "dnd", "invisible"]);

/** Icon for a status badge (null: plain), with or without unread dot. */
function icon(badge: TrayState["badge"], unread: boolean): Electron.NativeImage {
  const name = `palaver-${badge !== null && badges.has(badge) ? badge : "plain"}${unread ? "-unread" : ""}`;
  if (process.platform === "darwin") {
    // Template image (macOS).
    const image = nativeImage.createFromPath(path.join(iconDir(), `${name}Template.png`));
    image.setTemplateImage(true);
    return image;
  }
  return nativeImage.createFromPath(path.join(iconDir(), `${name}.png`));
}

/** Whether the desktop shows tray icons; Linux: org.kde.StatusNotifierWatcher has an owner. */
export function hasTrayHost(): Promise<boolean> {
  if (process.platform !== "linux") return Promise.resolve(true);
  return new Promise((resolve) => {
    execFile(
      "gdbus",
      [
        "call",
        "--session",
        "--timeout",
        "2",
        "--dest",
        "org.freedesktop.DBus",
        "--object-path",
        "/org/freedesktop/DBus",
        "--method",
        "org.freedesktop.DBus.NameHasOwner",
        "org.kde.StatusNotifierWatcher",
      ],
      { timeout: 3000 },
      (err, stdout) => {
        resolve(!err && stdout.includes("true"));
      },
    );
  });
}

/** Window bounds when hidden to the tray. */
const hiddenAt = new WeakMap<BrowserWindow, Rectangle>();

/** Hides the window to the tray; keeps its bounds for showWindow (X11 drift). */
export function toTray(win: BrowserWindow): void {
  if (!win.isMaximized() && !win.isFullScreen() && !win.isMinimized()) hiddenAt.set(win, win.getBounds());
  win.hide();
}

/** Hidden windows that were to be maximized: Electron's maximize() would show them, so showWindow does it. */
const maximizeOnShow = new WeakSet<BrowserWindow>();

/** Maximizes now when visible (or shown the first time), else with the next showWindow. */
export function maximizeWhenShown(win: BrowserWindow, now: boolean): void {
  if (now || win.isVisible()) {
    maximizeOnShow.delete(win);
    win.maximize();
  } else {
    maximizeOnShow.add(win);
  }
}

/** Drops a maximize that waited for showWindow (the window took another shape). */
export function forgetMaximizeOnShow(win: BrowserWindow): void {
  maximizeOnShow.delete(win);
}

/** Drops the bounds kept by toTray. */
export function forgetTrayBounds(win: BrowserWindow): void {
  hiddenAt.delete(win);
}

/** Shows, restores and focuses the window at its previous bounds. */
export function showWindow(win: BrowserWindow): void {
  if (win.isMinimized()) win.restore();
  const was = hiddenAt.get(win);
  hiddenAt.delete(win);
  if (was && !win.isVisible()) win.setBounds(was);
  if (maximizeOnShow.delete(win)) win.maximize();
  win.show();
  win.focus();
  // Raise past focus-stealing prevention.
  win.moveTop();
}

/** Creates or updates the tray icon and menu; menu rebuilt only on change. */
export function updateTray(state: TrayState, onAction: (action: TrayAction) => void): void {
  if (!tray) {
    tray = new Tray(icon(state.badge, state.unread));
    // Left click shows the window.
    tray.on("click", () => {
      onAction({ kind: "show" });
    });
  }
  const iconKey = `${state.badge ?? "plain"}${state.unread ? "-unread" : ""}`;
  if (iconKey !== lastIcon) {
    tray.setImage(icon(state.badge, state.unread));
    lastIcon = iconKey;
  }
  tray.setToolTip(state.tooltip);
  const key = JSON.stringify(state);
  if (key === lastMenu) return;
  lastMenu = key;
  tray.setContextMenu(Menu.buildFromTemplate(menu(state, onAction)));
}

function menu(state: TrayState, onAction: (action: TrayAction) => void): MenuItemConstructorOptions[] {
  const l = state.labels;
  const items: MenuItemConstructorOptions[] = [{ label: l.show, click: () => { onAction({ kind: "show" }); } }];
  if (state.status !== null) {
    const status = state.status;
    items.push(
      { type: "separator" },
      {
        label: l.status,
        submenu: state.statuses.map((s) => ({
          label: s.label,
          type: "radio" as const,
          checked: s.id === status,
          click: () => {
            onAction({ kind: "status", status: s.id });
          },
        })),
      },
    );
  }
  if (state.call) {
    const c = state.call;
    items.push(
      { type: "separator" },
      { label: c.channel, enabled: false },
      {
        label: l.mute,
        type: "checkbox",
        checked: !c.micOn,
        enabled: c.canSpeak && !c.deafened,
        click: () => {
          onAction({ kind: "mute" });
        },
      },
      {
        label: l.deafen,
        type: "checkbox",
        checked: c.deafened,
        click: () => {
          onAction({ kind: "deafen" });
        },
      },
      { label: l.leave, click: () => { onAction({ kind: "leave" }); } },
    );
  }
  items.push({ type: "separator" }, { label: l.quit, click: () => { onAction({ kind: "quit" }); } });
  return items;
}

/** Removes the tray icon. */
export function destroyTray(): void {
  tray?.destroy();
  tray = null;
  lastMenu = "";
  lastIcon = "";
}
