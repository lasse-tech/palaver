// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// `window.palaver` in the browser via web APIs (docs/architecture.md, "Web client").

import type { Bridge, ScreenSource } from "../shared/bridge";
import { cleanSettings } from "../shared/settings";
import * as sessions from "./session-store";

declare const __PALAVER_VERSION__: string;

const settingsKey = "palaver.settings";

/** Browser name and version from the user agent, e.g. "Firefox 142". */
function browserVersion(): string {
  const ua = navigator.userAgent;
  for (const [name, re] of [
    ["Firefox", /Firefox\/([\d.]+)/],
    ["Edge", /Edg\/([\d.]+)/],
    ["Chrome", /Chrome\/([\d.]+)/],
    ["Safari", /Version\/([\d.]+).*Safari/],
  ] as const) {
    const m = re.exec(ua);
    if (m?.[1]) return `${name} ${m[1]}`;
  }
  return ua;
}

/** OS from the user agent, as NodeJS.Platform. */
function osFromAgent(): NodeJS.Platform | undefined {
  const ua = navigator.userAgent;
  if (ua.includes("Android")) return "android";
  if (/iPhone|iPad|Mac OS X|Macintosh/.test(ua)) return "darwin";
  if (ua.includes("Windows")) return "win32";
  if (/Linux|X11/.test(ua)) return "linux";
  return undefined;
}

/** scrypt in a worker, one per call. */
function scrypt(password: string, salt: Uint8Array): Promise<Uint8Array> {
  const worker = new Worker(new URL("./scrypt.worker.ts", import.meta.url), { type: "module" });
  return new Promise<Uint8Array>((resolve, reject) => {
    worker.addEventListener("message", (event: MessageEvent<{ key?: Uint8Array; error?: string }>) => {
      worker.terminate();
      if (event.data.key) resolve(event.data.key);
      else reject(new Error(event.data.error ?? "scrypt failed"));
    });
    worker.addEventListener("error", (event) => {
      worker.terminate();
      reject(new Error(event.message));
    });
    worker.postMessage({ password, salt });
  }).finally(() => {
    worker.terminate();
  });
}

/** Offers a file for download; always true. */
function download(name: string, content: Blob): boolean {
  const url = URL.createObjectURL(content);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.rel = "noopener";
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => {
    URL.revokeObjectURL(url);
  }, 10_000);
  return true;
}

export function install(): void {
  // Idle time from the last input.
  let lastInput = Date.now();
  const touch = (): void => {
    lastInput = Date.now();
  };
  for (const type of ["pointerdown", "pointermove", "keydown", "wheel", "touchstart"]) {
    window.addEventListener(type, touch, { capture: true, passive: true });
  }

  const canShare = "mediaDevices" in navigator && "getDisplayMedia" in navigator.mediaDevices;

  // Stand-in source; the browser picker chooses.
  const browserSource: ScreenSource = { id: "browser", name: "", screen: null, thumbnail: "" };

  const bridge: Bridge = {
    platform: "web",
    versions: { app: __PALAVER_VERSION__, electron: "", chrome: browserVersion(), node: "", v8: "" },
    arch: "",
    osVersion: "",
    server: location.origin,
    canShareScreen: canShare,
    canShareAudio: canShare,
    systemLanguages: [...navigator.languages],
    loadSessions: () => sessions.loadSessions(),
    saveSessions: (list) => sessions.saveSessions(list),
    async sessionStorage() {
      return (await sessions.hasSession())
        ? { protection: "browser", backend: "IndexedDB" }
        : { protection: "", backend: "" };
    },
    focusWindow() {
      window.focus();
      return Promise.resolve();
    },
    idleSeconds: () => Promise.resolve(Math.floor((Date.now() - lastInput) / 1000)),
    listScreenSources: () => Promise.resolve(canShare ? [browserSource] : []),
    selectScreenSource: () => Promise.resolve(),
    openExternal(url) {
      // Like the desktop and Android: web links and mail only.
      if (/^(https?|mailto):/i.test(url)) window.open(url, "_blank", "noopener,noreferrer");
      return Promise.resolve();
    },
    scrypt,
    saveTextFile: (defaultName, content) =>
      Promise.resolve(download(defaultName, new Blob([content], { type: "text/plain;charset=utf-8" }))),
    saveFile: (defaultName, content) => Promise.resolve(download(defaultName, new Blob([content as BlobPart]))),
    copyText: (text) => navigator.clipboard.writeText(text),
    certificate: () => Promise.resolve(null),
    loadSettings() {
      let json: string | null = null;
      try {
        json = localStorage.getItem(settingsKey);
      } catch {
        // Storage blocked: defaults.
      }
      return Promise.resolve(cleanSettings(json));
    },
    saveSettings(settings) {
      try {
        localStorage.setItem(settingsKey, JSON.stringify(settings));
      } catch {
        // Storage blocked.
      }
      return Promise.resolve();
    },
    notificationPermission() {
      return "Notification" in window ? Notification.permission : "denied";
    },
    async requestNotifications() {
      if (!("Notification" in window)) return false;
      if (Notification.permission === "default") return (await Notification.requestPermission()) === "granted";
      return Notification.permission === "granted";
    },
  };

  const os = osFromAgent();
  if (os) bridge.os = os;

  window.palaver = bridge;
}
