// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// `window.palaver` on Android via `palaverNative` (NativeBridge.kt); events as {"event"}, screen frames as JPEG ArrayBuffers.

import {
  type Bridge,
  type CallAction,
  type NotificationAction,
  type NotificationTarget,
  type FetchedPage,
  type LocalNetworkState,
  type ScreenSource,
  type SessionStorageInfo,
  sessionList,
} from "../shared/bridge";
import { cleanSettings } from "../shared/settings";

/** Start-up values (MainActivity.bridgeScript). */
export interface AndroidConfig {
  version: string;
  /** Version of the Android System WebView (Chromium). */
  webview: string;
  osVersion: string;
  arch: string;
  languages: string[];
  /** WebView accepts ArrayBuffers (screen sharing). */
  screenCapture: boolean;
}

interface NativePort {
  postMessage(message: string): void;
  addEventListener(
    type: "message",
    listener: (event: MessageEvent<string | ArrayBuffer>) => void,
  ): void;
}

declare global {
  // WebView message port (own origin only).
  var palaverNative: NativePort | undefined;
}

type NativeMessage =
  | { id: number; result: unknown }
  | { id: number; error: string }
  | { event: "back" }
  | { event: "call"; action: CallAction }
  | ({ event: "openChannel" } & NotificationTarget)
  | { event: "joinLink"; link: string }
  | { event: "notification"; action: NotificationAction }
  | { event: "background"; hidden: boolean }
  | { event: "screenStopped" };

/** Shared screen: canvas the frames are drawn into. */
interface Screen {
  canvas: HTMLCanvasElement;
  context: CanvasRenderingContext2D;
  onEnded: () => void;
}

/** Default canvas stream frame rate (ScreenCapture.kt). */
const screenFps = 15;

function toBase64(bytes: Uint8Array): string {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s);
}

function fromBase64(text: string): Uint8Array {
  return Uint8Array.from(atob(text), (c) => c.charCodeAt(0));
}

export function install(config: AndroidConfig): void {
  const port = globalThis.palaverNative;
  if (!port) throw new Error("palaverNative missing");

  const pending = new Map<
    number,
    { resolve: (value: unknown) => void; reject: (err: Error) => void }
  >();
  let nextId = 1;
  const openChannelHandlers = new Set<(target: NotificationTarget) => void>();
  const joinLinkHandlers = new Set<(link: string) => void>();
  const callHandlers = new Set<(action: CallAction) => void>();
  const backgroundHandlers = new Set<(hidden: boolean) => void>();
  const notificationHandlers = new Set<(action: NotificationAction) => void>();
  let screen: Screen | null = null;

  /** Draws a frame, then requests the next. */
  async function drawFrame(jpeg: ArrayBuffer): Promise<void> {
    try {
      const s = screen;
      if (!s) return;
      const bitmap = await createImageBitmap(
        new Blob([jpeg], { type: "image/jpeg" }),
      );
      if (
        s.canvas.width !== bitmap.width ||
        s.canvas.height !== bitmap.height
      ) {
        s.canvas.width = bitmap.width;
        s.canvas.height = bitmap.height;
      }
      s.context.drawImage(bitmap, 0, 0);
      bitmap.close();
    } finally {
      port?.postMessage(
        JSON.stringify({ id: 0, method: "frameDone", args: [] }),
      );
    }
  }

  function onEvent(msg: Exclude<NativeMessage, { id: number }>): void {
    switch (msg.event) {
      case "back": {
        // Back gesture: cancellable palaver-back event (lib/back.ts), else native.
        const back = new Event("palaver-back", { cancelable: true });
        window.dispatchEvent(back);
        if (!back.defaultPrevented) void call("backUnhandled");
        return;
      }
      case "call":
        for (const h of callHandlers) h(msg.action);
        return;
      case "openChannel":
        for (const h of openChannelHandlers) h({ server: msg.server, channel: msg.channel });
        return;
      case "joinLink":
        for (const h of joinLinkHandlers) h(msg.link);
        return;
      case "notification":
        for (const h of notificationHandlers) h(msg.action);
        return;
      case "background":
        for (const h of backgroundHandlers) h(msg.hidden);
        return;
      case "screenStopped": {
        const s = screen;
        screen = null;
        s?.onEnded();
        return;
      }
    }
  }

  port.addEventListener("message", (event) => {
    if (event.data instanceof ArrayBuffer) {
      void drawFrame(event.data);
      return;
    }
    const msg = JSON.parse(event.data) as NativeMessage;
    if ("event" in msg) {
      onEvent(msg);
      return;
    }
    const waiting = pending.get(msg.id);
    if (!waiting) return;
    pending.delete(msg.id);
    if ("error" in msg) waiting.reject(new Error(msg.error));
    else waiting.resolve(msg.result);
  });

  function call(method: string, ...args: unknown[]): Promise<unknown> {
    const id = nextId++;
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject });
      port?.postMessage(JSON.stringify({ id, method, args }));
    });
  }

  // Long-press menus (Android reports a long press as contextmenu; a handled one is cancelled): a tick, as natively.
  window.addEventListener("contextmenu", (e) => {
    if (e.defaultPrevented) void call("longPress");
  });

  const bridge: Bridge = {
    platform: "android",
    versions: {
      app: config.version,
      electron: "",
      chrome: config.webview,
      node: "",
      v8: "",
    },
    arch: config.arch,
    osVersion: config.osVersion,
    systemLanguages: config.languages,
    // SessionStore keeps one sealed string: the session list as JSON.
    async loadSessions() {
      const json = (await call("loadSession")) as string | null;
      if (json === null) return [];
      try {
        return sessionList(JSON.parse(json));
      } catch {
        await call("clearSession");
        return [];
      }
    },
    async saveSessions(sessions) {
      if (sessions.length === 0) await call("clearSession");
      else await call("saveSession", JSON.stringify(sessions));
    },
    async idleSeconds() {
      return (await call("idleSeconds")) as number;
    },
    async sessionStorage() {
      return (await call("sessionStorage")) as SessionStorageInfo;
    },
    async listScreenSources() {
      return (await call("listScreenSources")) as ScreenSource[];
    },
    async selectScreenSource(id) {
      await call("selectScreenSource", id);
    },
    async openExternal(url) {
      await call("openExternal", url);
    },
    async scrypt(password, salt) {
      return fromBase64(
        (await call("scrypt", password, toBase64(salt))) as string,
      );
    },
    async saveTextFile(defaultName, content) {
      return (await call("saveTextFile", defaultName, content)) as boolean;
    },
    async saveFile(defaultName, content) {
      return (await call("saveFile", defaultName, toBase64(content))) as boolean;
    },
    async copyText(text) {
      await call("copyText", text);
    },
    certificate: () => Promise.resolve(null),
    async focusWindow() {
      await call("focusWindow");
    },
    async loadSettings() {
      return cleanSettings((await call("loadSettings")) as string | null);
    },
    async saveSettings(settings) {
      await call("saveSettings", JSON.stringify(settings));
    },
    async fetchPage(url) {
      return (await call("fetchPage", url)) as FetchedPage | null;
    },
    async fetchImage(url) {
      const image = (await call("fetchImage", url)) as { type: string; data: string } | null;
      return image ? { type: image.type, data: fromBase64(image.data) } : null;
    },
    async localNetwork(hosts) {
      return (await call("localNetwork", hosts)) as LocalNetworkState;
    },
    async fullscreenOrientation(orientation) {
      await call("fullscreenOrientation", orientation);
    },
    async scanQrCode() {
      return (await call("scanQrCode")) as string | null;
    },
    async requestLocalNetwork() {
      return (await call("requestLocalNetwork")) as boolean;
    },
    async requestNotifications() {
      return (await call("requestNotifications")) as boolean;
    },
    async callState(notice) {
      await call("callState", notice);
    },
    async notify(target, title, body, actions) {
      await call("notify", target.server, target.channel, title, body, actions ?? null);
    },
    async clearNotification(target) {
      await call("clearNotification", target.server, target.channel);
    },
    async takeOpenChannel() {
      return (await call("takeOpenChannel")) as NotificationTarget | null;
    },
    onOpenChannel(handler) {
      openChannelHandlers.add(handler);
      return () => openChannelHandlers.delete(handler);
    },
    async takeJoinLink() {
      return (await call("takeJoinLink")) as string | null;
    },
    onJoinLink(handler) {
      joinLinkHandlers.add(handler);
      return () => joinLinkHandlers.delete(handler);
    },
    onBackground(handler) {
      backgroundHandlers.add(handler);
      return () => backgroundHandlers.delete(handler);
    },
    onCallAction(handler) {
      callHandlers.add(handler);
      return () => callHandlers.delete(handler);
    },
    onNotificationAction(handler) {
      notificationHandlers.add(handler);
      return () => notificationHandlers.delete(handler);
    },
  };

  // Screen capture only with ArrayBuffer support.
  if (config.screenCapture) {
    bridge.captureScreen = async (onEnded, want) => {
      const fps = want?.fps ?? screenFps;
      // Capture size; null: declined.
      const size = (await call("startScreenCapture", want?.maxSide ?? 1280, fps)) as {
        width: number;
        height: number;
      } | null;
      if (!size) return null;
      // Canvas sized before captureStream.
      const canvas = document.createElement("canvas");
      canvas.width = size.width;
      canvas.height = size.height;
      const context = canvas.getContext("2d");
      const track = canvas.captureStream(fps).getVideoTracks()[0];
      if (!context || !track) {
        await call("stopScreenCapture");
        return null;
      }
      screen = { canvas, context, onEnded };
      return track;
    };
    bridge.stopScreenCapture = async () => {
      screen = null;
      await call("stopScreenCapture");
    };
  }

  window.palaver = bridge;
}
