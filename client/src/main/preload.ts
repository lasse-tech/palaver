// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import { contextBridge, ipcRenderer } from "electron";

import { type AppAudioSource, type AppAudioStatus, type Bridge, Channel, type PickedFile, type TrayAction } from "../shared/bridge";

// The main process passes values known at start-up as --palaver-<name>=<v>.
function arg(name: string): string | undefined {
  const prefix = `--palaver-${name}=`;
  return process.argv.find((a) => a.startsWith(prefix))?.slice(prefix.length);
}

const bridge: Bridge = {
  platform: process.platform,
  versions: {
    app: arg("version") ?? "",
    electron: process.versions.electron,
    chrome: process.versions.chrome,
    node: process.versions.node,
    v8: process.versions.v8,
  },
  arch: process.arch,
  osVersion: process.getSystemVersion(),
  loadSessions: () => ipcRenderer.invoke(Channel.loadSessions) as ReturnType<Bridge["loadSessions"]>,
  saveSessions: (sessions) => ipcRenderer.invoke(Channel.saveSessions, sessions) as Promise<void>,
  idleSeconds: () => ipcRenderer.invoke(Channel.idleSeconds) as Promise<number>,
  systemIdle: {
    locked: () => ipcRenderer.invoke(Channel.systemLocked) as Promise<boolean>,
    onAway: (handler) => {
      const listener = (): void => {
        handler();
      };
      ipcRenderer.on(Channel.systemAway, listener);
      return () => {
        ipcRenderer.off(Channel.systemAway, listener);
      };
    },
  },
  focusWindow: () => ipcRenderer.invoke(Channel.focusWindow) as Promise<void>,
  sessionStorage: () => ipcRenderer.invoke(Channel.sessionStorage) as ReturnType<Bridge["sessionStorage"]>,
  listScreenSources: () =>
    ipcRenderer.invoke(Channel.listScreenSources) as ReturnType<Bridge["listScreenSources"]>,
  selectScreenSource: (id) => ipcRenderer.invoke(Channel.selectScreenSource, id) as Promise<void>,
  openExternal: (url) => ipcRenderer.invoke(Channel.openExternal, url) as Promise<void>,
  scrypt: (password, salt) => ipcRenderer.invoke(Channel.scrypt, password, salt) as Promise<Uint8Array>,
  saveTextFile: (name, content) => ipcRenderer.invoke(Channel.saveTextFile, name, content) as Promise<boolean>,
  saveFile: (name, content) => ipcRenderer.invoke(Channel.saveFile, name, content) as Promise<boolean>,
  pickFiles: (filter, maxBytes) =>
    ipcRenderer.invoke(Channel.pickFiles, filter, maxBytes) as Promise<PickedFile[] | null>,
  copyText: (text) => ipcRenderer.invoke(Channel.copyText, text) as Promise<void>,
  editCommand: (command) => ipcRenderer.invoke(Channel.editCommand, command) as Promise<void>,
  certificate: (host) => ipcRenderer.invoke(Channel.certificate, host) as ReturnType<Bridge["certificate"]>,
  canShareAudio: process.platform === "win32",
  ...(process.platform === "linux"
    ? {
        appAudio: {
          available: () => ipcRenderer.invoke(Channel.appAudioAvailable) as Promise<AppAudioStatus>,
          sources: () => ipcRenderer.invoke(Channel.appAudioSources) as Promise<AppAudioSource[]>,
          windowPid: (id: string) => ipcRenderer.invoke(Channel.appAudioWindowPid, id) as Promise<number | null>,
          start: (pid: number) => ipcRenderer.invoke(Channel.appAudioStart, pid) as Promise<boolean>,
          stop: () => ipcRenderer.invoke(Channel.appAudioStop) as Promise<void>,
        },
        currentGame: () => ipcRenderer.invoke(Channel.currentGame) as Promise<string | null>,
      }
    : {}),
  ...(process.platform === "linux" || process.platform === "darwin"
    ? {
        storeSound: (server: string, event: string, version: number, wav: Uint8Array) =>
          ipcRenderer.invoke(Channel.storeSound, server, event, version, wav) as Promise<boolean>,
        playSound: (server: string, event: string, version: number, volume: number, output: string | null) =>
          ipcRenderer.invoke(Channel.playSound, server, event, version, volume, output) as Promise<boolean>,
      }
    : {}),
  systemLanguages: arg("languages")?.split(",").filter(Boolean) ?? [],
  loadSettings: () => ipcRenderer.invoke(Channel.loadSettings) as ReturnType<Bridge["loadSettings"]>,
  saveSettings: (settings) => ipcRenderer.invoke(Channel.saveSettings, settings) as Promise<void>,
  fetchPage: (url) => ipcRenderer.invoke(Channel.fetchPage, url) as ReturnType<NonNullable<Bridge["fetchPage"]>>,
  fetchImage: (url) => ipcRenderer.invoke(Channel.fetchImage, url) as ReturnType<NonNullable<Bridge["fetchImage"]>>,
  trayAvailable: () => ipcRenderer.invoke(Channel.trayAvailable) as Promise<boolean>,
  setTray: (state) => ipcRenderer.invoke(Channel.setTray, state) as Promise<void>,
  setPushToTalk: (key, description) => ipcRenderer.invoke(Channel.setPushToTalk, key, description) as Promise<boolean>,
  onPushToTalk: (handler) => {
    const listener = (_e: Electron.IpcRendererEvent, down: boolean): void => {
      handler(down);
    };
    ipcRenderer.on(Channel.pushToTalk, listener);
    return () => {
      ipcRenderer.off(Channel.pushToTalk, listener);
    };
  },
  onUpdateInstalled: (handler) => {
    const listener = (): void => {
      handler();
    };
    ipcRenderer.on(Channel.updateInstalled, listener);
    return () => {
      ipcRenderer.off(Channel.updateInstalled, listener);
    };
  },
  onQuitting: (handler) => {
    const listener = (): void => {
      void handler()
        .catch(() => undefined)
        .then(() => {
          ipcRenderer.send(Channel.quitReady);
        });
    };
    ipcRenderer.on(Channel.quitting, listener);
    return () => {
      ipcRenderer.off(Channel.quitting, listener);
    };
  },
  restart: () => ipcRenderer.invoke(Channel.restart) as Promise<void>,
  windowShape: (shape) => ipcRenderer.invoke(Channel.windowShape, shape) as Promise<void>,
  onTrayAction: (handler) => {
    const listener = (_e: Electron.IpcRendererEvent, action: TrayAction): void => {
      handler(action);
    };
    ipcRenderer.on(Channel.trayAction, listener);
    return () => {
      ipcRenderer.off(Channel.trayAction, listener);
    };
  },
};

contextBridge.exposeInMainWorld("palaver", bridge);
