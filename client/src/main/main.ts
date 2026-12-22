// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import { scrypt as scryptCallback } from "node:crypto";
import { readFile, stat, writeFile } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";

import {
  app,
  BrowserWindow,
  clipboard,
  dialog,
  type DesktopCapturerSource,
  desktopCapturer,
  ipcMain,
  type IpcMainInvokeEvent,
  Menu,
  nativeTheme,
  type OpenDialogOptions,
  powerMonitor,
  session,
  shell,
} from "electron";

import {
  type CertificateInfo,
  Channel,
  type PickedFile,
  type PickFilter,
  defaultSettings,
  type EditCommand,
  editCommands,
  type ScreenSource,
  type Settings,
  type PttBinding,
  type StoredSession,
  type TrayAction,
  type TrayState,
  type WindowShape,
} from "../shared/bridge";
import { cleanSettings } from "../shared/settings";
import { fetchImage, fetchPage } from "./preview";
import { setPushToTalk, stopPushToTalk } from "./ptt";
import { destroyTray, forgetMaximizeOnShow, forgetTrayBounds, hasTrayHost, maximizeWhenShown, showWindow, toTray, updateTray } from "./tray";
import { appAudioSources, appAudioStatus, startAppAudio, stopAppAudio, windowPid } from "./appaudio";
import { currentGame } from "./games";
import { screenLocked } from "./lock";
import { keyringAvailable, loadSessions, pendingSaves, saveSessions, sessionStorageInfo } from "./session";
import { playSound, storeSound } from "./sounds";
import { openDir, rememberOpenDir, rememberSaveDir, saveDir, trackWindow, windowSize } from "./state";
import { relaunchInstalled, watchForUpdate } from "./update";

// --version / --help: print and exit before startup.
{
  const args = process.argv.slice(app.isPackaged ? 1 : 2);
  if (args.includes("--version") || args.includes("-v")) {
    process.stdout.write(`palaver ${app.getVersion()} (Electron ${process.versions.electron}, Chromium ${process.versions.chrome})\n`);
    process.exit(0);
  }
  if (args.includes("--help") || args.includes("-h")) {
    process.stdout.write(
      [
        "Usage: palaver [--version] [--help]",
        "",
        "Palaver – voice, text and screen chat for gamers.",
        "Started without options, it opens the app (or brings its window back).",
        "",
        "  -v, --version  print the version and exit",
        "  -h, --help     print this help and exit",
        "",
      ].join("\n"),
    );
    process.exit(0);
  }
}

// Autoplay without user gesture.
app.commandLine.appendSwitch("autoplay-policy", "no-user-gesture-required");

const settingsFile = (): string => path.join(app.getPath("userData"), "settings.json");

/** Stored settings, cleaned (shared/settings.ts). */
async function loadSettings(): Promise<Settings> {
  try {
    return cleanSettings(await readFile(settingsFile(), "utf8"));
  } catch {
    return { ...defaultSettings };
  }
}

// Window background per theme (bg-200).
const windowBackground = (): string =>
  currentSettings.theme === "neon"
    ? "#170d2d"
    : currentSettings.theme === "office"
      ? "#fafbfc"
      : nativeTheme.shouldUseDarkColors
        ? "#1b1f24"
        : "#faf9f6";

/** Sets nativeTheme.themeSource (Neon: dark, Office: light) and window backgrounds. */
function applyTheme(s: Settings): void {
  nativeTheme.themeSource = s.theme === "neon" ? "dark" : s.theme === "office" ? "light" : s.theme;
  for (const win of BrowserWindow.getAllWindows()) win.setBackgroundColor(windowBackground());
}

async function saveSettings(s: Settings): Promise<void> {
  const clean = cleanSettings(JSON.stringify(s));
  currentSettings = clean;
  applyTheme(clean);
  await writeFile(settingsFile(), JSON.stringify(clean), { mode: 0o600 });
}

/** scrypt with the parameters of docs/e2ee.md. */
function scrypt(password: string, salt: Uint8Array): Promise<Uint8Array> {
  return new Promise((resolve, reject) => {
    scryptCallback(
      password.normalize("NFKC"),
      salt,
      32,
      { N: 2 ** 17, r: 8, p: 1, maxmem: 256 * 1024 * 1024 },
      (err, key) => {
        if (err) reject(err);
        else resolve(new Uint8Array(key));
      },
    );
  });
}

/** The packaged page (renderer/index.html). */
const appPage = pathToFileURL(path.join(import.meta.dirname, "../renderer/index.html"));

/** Whether a URL is the app's own page (any hash or query). */
function isAppUrl(url: string): boolean {
  try {
    const u = new URL(url);
    // Windows paths ignore case (drive letter).
    const same = process.platform === "win32" ? (a: string, b: string) => a.toLowerCase() === b.toLowerCase() : Object.is;
    return u.protocol === "file:" && same(decodeURIComponent(u.pathname), decodeURIComponent(appPage.pathname));
  } catch {
    return false;
  }
}

/** ipcMain.handle for the app's own page in the main frame only (defence in depth: only it gets the preload). */
function handle(channel: string, listener: (e: IpcMainInvokeEvent, ...args: never[]) => unknown): void {
  ipcMain.handle(channel, (e, ...args: unknown[]) => {
    const frame = e.senderFrame;
    if (!frame || frame !== e.sender.mainFrame || !isAppUrl(frame.url)) throw new Error("IPC from another frame");
    return listener(e, ...(args as never[]));
  });
}

/** What may leave the app as a link: http(s), and mailto with at most subject and body (no attach=). */
function externalUrl(raw: string): string | null {
  let u: URL;
  try {
    u = new URL(raw);
  } catch {
    return null;
  }
  if (u.protocol === "http:" || u.protocol === "https:") return u.href;
  if (u.protocol !== "mailto:") return null;
  for (const key of [...u.searchParams.keys()]) {
    if (!["subject", "body"].includes(key.toLowerCase())) u.searchParams.delete(key);
  }
  return u.href;
}

async function saveTextFile(defaultName: string, content: string): Promise<boolean> {
  const win = BrowserWindow.getFocusedWindow();
  const options = { defaultPath: path.join(app.getPath("documents"), path.basename(defaultName)) };
  const result = win ? await dialog.showSaveDialog(win, options) : await dialog.showSaveDialog(options);
  if (result.canceled || !result.filePath) return false;
  await writeFile(result.filePath, content, { mode: 0o600 });
  return true;
}

/** Saves an attachment via save dialog. */
async function saveFile(defaultName: string, content: Uint8Array): Promise<boolean> {
  const win = BrowserWindow.getFocusedWindow();
  const options = { defaultPath: path.join(saveDir(), path.basename(defaultName)) };
  const result = win ? await dialog.showSaveDialog(win, options) : await dialog.showSaveDialog(options);
  if (result.canceled || !result.filePath) return false;
  await writeFile(result.filePath, content);
  rememberSaveDir(path.dirname(result.filePath));
  return true;
}

/** Content types by file extension. */
const fileTypes: Record<string, string> = {
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".gif": "image/gif",
  ".webp": "image/webp",
  ".mp4": "video/mp4",
  ".webm": "video/webm",
  ".md": "text/markdown",
  ".markdown": "text/markdown",
};

/** Picks and reads files to attach; data null over maxBytes. */
async function pickFiles(filter: PickFilter, maxBytes: number): Promise<PickedFile[] | null> {
  const win = BrowserWindow.getFocusedWindow();
  const options: OpenDialogOptions = {
    defaultPath: openDir(),
    properties: ["openFile", "multiSelections"],
    filters: [
      { name: filter.name, extensions: filter.extensions },
      { name: filter.all, extensions: ["*"] },
    ],
  };
  const result = win ? await dialog.showOpenDialog(win, options) : await dialog.showOpenDialog(options);
  const first = result.filePaths[0];
  if (result.canceled || first === undefined) return null;
  rememberOpenDir(path.dirname(first));
  return Promise.all(
    result.filePaths.map(async (p) => {
      const size = (await stat(p)).size;
      const name = path.basename(p);
      const type = fileTypes[path.extname(p).toLowerCase()] ?? "text/plain";
      return { name, type, size, data: size > maxBytes ? null : new Uint8Array(await readFile(p)) };
    }),
  );
}

// Certificates by host, recorded during verification.
const certificates = new Map<string, CertificateInfo>();

// Listed screen sources and the one the next getDisplayMedia captures.
let listedSources: DesktopCapturerSource[] = [];
let selectedSourceId: string | null = null;

async function listScreenSources(): Promise<ScreenSource[]> {
  listedSources = await desktopCapturer.getSources({
    types: ["screen", "window"],
    thumbnailSize: { width: 320, height: 180 },
  });
  // Screen index/count for localized names.
  const screens = listedSources.filter((s) => s.id.startsWith("screen:"));
  return listedSources.map((s) => ({
    id: s.id,
    name: s.name,
    screen: s.id.startsWith("screen:") ? { index: screens.indexOf(s) + 1, count: screens.length } : null,
    thumbnail: s.thumbnail.toDataURL(),
  }));
}

// --- window and tray -------------------------------------------------------

/** Settings as last loaded or saved. */
let currentSettings: Settings = { ...defaultSettings };
let mainWindow: BrowserWindow | null = null;
/** Set once Palaver quits. */
let quitting = false;
/** Whether the desktop shows tray icons (tray.ts). */
let trayHost: Promise<boolean> = Promise.resolve(false);
/** A newer build was installed over the running one (update.ts). */
let updateInstalled = false;
/** The tray icon exists. */
let trayShown = false;
/** Tray state the renderer last sent. */
let lastTrayState: TrayState | null = null;

function quit(): void {
  quitting = true;
  app.quit();
}

/** Reduces the tray to open/quit while no window exists. */
function trayWithoutWindow(): void {
  if (!trayShown || quitting || lastTrayState === null) return;
  updateTray(
    { ...lastTrayState, tooltip: "Palaver", badge: null, unread: false, status: null, statuses: [], call: null },
    trayAction,
  );
}

/** Handles a tray menu click; forwards all but show/quit to the renderer. */
function trayAction(action: TrayAction): void {
  const win = mainWindow;
  if (action.kind === "quit") {
    quit();
    return;
  }
  if (!win) {
    if (action.kind === "show") createWindow();
    return;
  }
  if (action.kind === "show") {
    showWindow(win);
    return;
  }
  win.webContents.send(Channel.trayAction, action);
}

/** App window default and minimum size. */
const appSize = { width: 1280, height: 800 };
const appMinSize = { width: 900, height: 600 };
/** Wait for the renderer's window shape before showing anyway. */
const shapeWaitMs = 5000;
/** Window is in compact sign-in shape (Bridge.windowShape). */
let compactWindow = false;
/** Windows shown once; later shapes never show them again (closed to tray). */
const revealed = new WeakSet<BrowserWindow>();

/** Applies compact or main window shape; shows the window the first time. */
function shapeWindow(win: BrowserWindow, shape: WindowShape): void {
  const first = !revealed.has(win);
  revealed.add(win);
  // Hidden in the tray: new shape wins over the bounds kept by toTray.
  if (!first && !win.isVisible()) forgetTrayBounds(win);
  if (shape.kind === "compact") {
    const width = Math.max(1, Math.round(shape.width));
    const height = Math.max(1, Math.round(shape.height));
    if (!compactWindow) {
      compactWindow = true;
      forgetMaximizeOnShow(win);
      if (win.isMaximized()) win.unmaximize();
      if (win.isFullScreen()) win.setFullScreen(false);
      win.setMinimumSize(1, 1);
      win.setResizable(false);
      win.setMaximizable(false);
      win.setFullScreenable(false);
    }
    win.setContentSize(width, height);
    if (first) {
      win.center();
      win.show();
    }
    return;
  }
  if (compactWindow || first) {
    compactWindow = false;
    win.setResizable(true);
    win.setMaximizable(true);
    win.setFullScreenable(true);
    win.setMinimumSize(appMinSize.width, appMinSize.height);
    const size = windowSize(appSize);
    win.setSize(size.width, size.height);
    if (!first) win.center();
    if (size.maximized) maximizeWhenShown(win, first);
    else forgetMaximizeOnShow(win);
  }
  if (first) win.show();
}

function createWindow(): void {
  // Saved size; hidden until the renderer sends its shape.
  const size = windowSize(appSize);
  const win = new BrowserWindow({
    width: size.width,
    height: size.height,
    minWidth: appMinSize.width,
    minHeight: appMinSize.height,
    show: false,
    title: "Palaver",
    icon: path.join(import.meta.dirname, "../icon.png"),
    backgroundColor: windowBackground(),
    webPreferences: {
      preload: path.join(import.meta.dirname, "preload.cjs"),
      contextIsolation: true,
      // No background throttling (voice, heartbeat).
      backgroundThrottling: false,
      sandbox: true,
      nodeIntegration: false,
      additionalArguments: [
        `--palaver-version=${app.getVersion()}`,
        `--palaver-languages=${app.getPreferredSystemLanguages().join(",")}`,
      ],
    },
  });

  // Links open externally; no in-app navigation.
  win.webContents.setWindowOpenHandler(({ url }) => {
    const external = externalUrl(url);
    if (external) void shell.openExternal(external);
    return { action: "deny" };
  });
  win.webContents.on("will-navigate", (e) => {
    e.preventDefault();
  });

  // Close to tray (not on macOS).
  win.on("close", (e) => {
    if (quitting || !trayShown || !currentSettings.closeToTray || process.platform === "darwin") return;
    e.preventDefault();
    toTray(win);
  });
  win.on("closed", () => {
    if (mainWindow === win) mainWindow = null;
    if (mainWindow === null) trayWithoutWindow();
  });

  // Ctrl+Q quits (not on macOS).
  win.webContents.on("before-input-event", (e, input) => {
    if (
      input.type === "keyDown" &&
      process.platform !== "darwin" &&
      input.control &&
      !input.shift &&
      !input.alt &&
      input.key.toLowerCase() === "q"
    ) {
      e.preventDefault();
      quit();
    }
  });

  trackWindow(win, () => compactWindow);
  // Fallback: show without a shape.
  setTimeout(() => {
    if (!win.isDestroyed() && !revealed.has(win)) shapeWindow(win, { kind: "main" });
  }, shapeWaitMs);

  mainWindow = win;
  // Re-send update notice to a new window.
  win.webContents.on("did-finish-load", () => {
    if (updateInstalled) win.webContents.send(Channel.updateInstalled);
  });
  void win.loadFile(path.join(import.meta.dirname, "../renderer/index.html"));
}

// AppUserModelID = build.appId; not for Store packages.
if (process.platform === "win32" && !process.windowsStore) app.setAppUserModelId("de.iguild.palaver");

// Single instance; a second start shows the first window.
if (!app.requestSingleInstanceLock()) {
  app.exit(0);
}
app.on("second-instance", () => {
  if (mainWindow) showWindow(mainWindow);
  else if (app.isReady()) createWindow();
});

// Shutdown and signals quit.
powerMonitor.on("shutdown", quit);
// Lock or suspend: notify the renderer (AFK).
const away = (): void => {
  mainWindow?.webContents.send(Channel.systemAway);
};
powerMonitor.on("lock-screen", away);
powerMonitor.on("suspend", away);
for (const signal of ["SIGTERM", "SIGHUP", "SIGINT"] as const) process.on(signal, quit);

void app.whenReady().then(async () => {
  // Application menu on macOS only.
  Menu.setApplicationMenu(
    process.platform === "darwin"
      ? Menu.buildFromTemplate([{ role: "appMenu" }, { role: "editMenu" }, { role: "windowMenu" }])
      : null,
  );
  currentSettings = await loadSettings();
  applyTheme(currentSettings);
  trayHost = hasTrayHost();
  // Start keyring probe.
  keyringAvailable().catch((err: unknown) => {
    console.warn("keyring", err);
  });

  const ses = session.defaultSession;
  ses.setCertificateVerifyProc((request, callback) => {
    const c = request.certificate;
    certificates.set(request.hostname, {
      subject: c.subjectName,
      issuer: c.issuerName,
      validFrom: c.validStart,
      validUntil: c.validExpiry,
      fingerprint: c.fingerprint,
    });
    // -3: use the result of Chromium's own verification.
    callback(-3);
  });
  // Granted permissions, to the app's own page only.
  const allowed = new Set(["media", "display-capture", "fullscreen", "notifications"]);
  ses.setPermissionRequestHandler((wc, permission, callback, details) => {
    callback(allowed.has(permission) && isAppUrl(details.requestingUrl) && wc === mainWindow?.webContents);
  });
  ses.setPermissionCheckHandler((wc, permission, requestingOrigin) => {
    return allowed.has(permission) && requestingOrigin.startsWith("file://") && (wc === null || wc === mainWindow?.webContents);
  });
  ses.setDisplayMediaRequestHandler((request, callback) => {
    const source = listedSources.find((s) => s.id === selectedSourceId);
    selectedSourceId = null;
    if (!source) {
      callback({});
      return;
    }
    // Loopback audio on Windows when requested.
    callback(
      process.platform === "win32" && request.audioRequested ? { video: source, audio: "loopback" } : { video: source },
    );
  });

  handle(Channel.loadSessions, () => loadSessions());
  handle(Channel.saveSessions, (_e, s: StoredSession[]) => saveSessions(s));
  handle(Channel.sessionStorage, () => sessionStorageInfo());
  handle(Channel.idleSeconds, () => powerMonitor.getSystemIdleTime());
  handle(Channel.systemLocked, () => screenLocked());
  handle(Channel.currentGame, () => currentGame());
  handle(Channel.focusWindow, (e) => {
    const win = BrowserWindow.fromWebContents(e.sender);
    if (win) showWindow(win);
  });
  handle(Channel.windowShape, (e, shape: WindowShape) => {
    const win = BrowserWindow.fromWebContents(e.sender);
    if (win) shapeWindow(win, shape);
  });
  handle(Channel.trayAvailable, () => trayHost);
  handle(Channel.restart, () => {
    // Release the single-instance lock for the new process.
    app.releaseSingleInstanceLock();
    relaunchInstalled();
    quit();
  });
  handle(Channel.setPushToTalk, (e, key: PttBinding | null, description?: string) =>
    setPushToTalk(key, description ?? "Push to talk", (down) => {
      if (!e.sender.isDestroyed()) e.sender.send(Channel.pushToTalk, down);
    }),
  );
  handle(Channel.setTray, async (_e, state: TrayState) => {
    if (!(await trayHost) || quitting) return;
    updateTray(state, trayAction);
    trayShown = true;
    lastTrayState = state;
  });
  handle(Channel.listScreenSources, () => listScreenSources());
  handle(Channel.selectScreenSource, (_e, id: string) => {
    selectedSourceId = id;
  });
  handle(Channel.openExternal, async (_e, url: string) => {
    const external = externalUrl(url);
    if (external) await shell.openExternal(external);
  });
  handle(Channel.copyText, (_e, text: string) => clipboard.writeText(text));
  handle(Channel.editCommand, (e, command: unknown) => {
    if (!editCommands.includes(command as EditCommand)) throw new Error("unknown edit command");
    e.sender[command as EditCommand]();
  });
  handle(Channel.scrypt, (_e, password: string, salt: Uint8Array) => scrypt(password, salt));
  handle(Channel.saveTextFile, (_e, name: string, content: string) => saveTextFile(name, content));
  handle(Channel.saveFile, (_e, name: string, content: Uint8Array) => saveFile(name, content));
  handle(Channel.appAudioAvailable, () => appAudioStatus());
  handle(Channel.appAudioSources, () => appAudioSources());
  handle(Channel.appAudioWindowPid, (_e, id: string) => windowPid(id));
  handle(Channel.appAudioStart, (_e, pid: number) => startAppAudio(pid));
  handle(Channel.appAudioStop, () => {
    stopAppAudio();
  });
  handle(Channel.storeSound, (_e, server: string, event: string, version: number, wav: Uint8Array) =>
    storeSound(server, event, version, wav),
  );
  handle(
    Channel.playSound,
    (_e, server: string, event: string, version: number, volume: number, output: string | null) =>
      playSound(server, event, version, volume, output),
  );
  handle(Channel.pickFiles, (_e, filter: PickFilter, maxBytes: number) => pickFiles(filter, maxBytes));
  handle(Channel.certificate, (_e, host: string) => certificates.get(host) ?? null);
  handle(Channel.loadSettings, () => loadSettings());
  handle(Channel.saveSettings, (_e, s: Settings) => saveSettings(s));
  handle(Channel.fetchPage, (_e, url: string) => fetchPage(url));
  handle(Channel.fetchImage, (_e, url: string) => fetchImage(url));

  createWindow();
  // Notify on update installed.
  watchForUpdate(() => {
    updateInstalled = true;
    mainWindow?.webContents.send(Channel.updateInstalled);
  });
});

/** Max wait for session saves on quit. */
const quitWaitMs = 30_000;

/** Max wait for the goodbye sound and renderer quit steps (lib/quit.ts). */
const farewellWaitMs = 6000;
/** Goodbye sound done or skipped. */
let farewellDone = false;

/** Asks the renderer for the goodbye sound; resolves when done or after farewellWaitMs. */
function farewell(): Promise<void> {
  const win = mainWindow;
  if (!win || win.isDestroyed() || win.webContents.isLoading()) return Promise.resolve();
  return new Promise((resolve) => {
    const done = (): void => {
      clearTimeout(timer);
      ipcMain.removeListener(Channel.quitReady, done);
      resolve();
    };
    const timer = setTimeout(done, farewellWaitMs);
    ipcMain.once(Channel.quitReady, done);
    win.webContents.send(Channel.quitting);
  });
}

// Quit after pending session saves and the goodbye sound (#14).
app.on("before-quit", (e) => {
  quitting = true;
  if (farewellDone && pendingSaves.size === 0) return;
  e.preventDefault();
  const timeout = new Promise<void>((resolve) => setTimeout(resolve, quitWaitMs));
  const sound = farewellDone ? Promise.resolve() : farewell();
  farewellDone = true;
  void Promise.all([sound, Promise.race([Promise.allSettled([...pendingSaves]), timeout])]).then(() => {
    pendingSaves.clear();
    app.quit();
  });
});

app.on("will-quit", () => {
  stopAppAudio();
  destroyTray();
  stopPushToTalk();
});

// macOS: keep running without windows; reopen on activate.
app.on("window-all-closed", () => {
  if (process.platform !== "darwin") app.quit();
});

app.on("activate", () => {
  if (app.isReady() && BrowserWindow.getAllWindows().length === 0) createWindow();
});
