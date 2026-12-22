// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Types shared by the main process, the preload script and the renderer.

/** Clipboard commands of the text context menu. */
export const editCommands = ["cut", "copy", "paste", "selectAll"] as const;
export type EditCommand = (typeof editCommands)[number];

/** Stored login: server, session token, unlocked identity key (PKCS#8, base64). */
export interface StoredSession {
  server: string;
  /** "": signed out, the server stays in the rail. */
  token: string;
  /** null: not unlocked on this device. */
  identity: string | null;
}

/** Stored sessions as parsed; older stores hold a single session instead of a list. */
export function sessionList(stored: unknown): StoredSession[] {
  if (Array.isArray(stored)) return stored as StoredSession[];
  return stored ? [stored as StoredSession] : [];
}

/** A screen or window the user can share. */
export interface ScreenSource {
  id: string;
  /** Window title; whole screens: localized from `screen`. */
  name: string;
  /** Whole screens only: 1-based index and screen count. */
  screen: { index: number; count: number } | null;
  /** PNG data URL of a small preview. */
  thumbnail: string;
}

/** TLS certificate a host presented, as verified by Chromium. */
export interface CertificateInfo {
  subject: string;
  issuer: string;
  /** Unix seconds. */
  validFrom: number;
  validUntil: number;
  /** SHA-256 fingerprint ("sha256/…"). */
  fingerprint: string;
}

/** How the session token is stored (user-only file). */
export interface SessionStorageInfo {
  /** keyring: OS keyring key; none: plain text; browser: IndexedDB, non-exportable key; "": nothing stored. */
  protection: "keyring" | "none" | "browser" | "";
  /** keychain, dpapi, gnome_libsecret, kwallet…, basic_text. */
  backend: string;
}

export type LanguageSetting = "system" | "de" | "en";
export type ThemeSetting = "system" | "light" | "dark" | "office" | "neon";
/** auto: online, idle after inactivity; invisible: offline to others. */
export type StatusSetting = "auto" | "idle" | "dnd" | "invisible";

/** Message spacing: compact or design-system Message. */
export type DensitySetting = "compact" | "normal";

/** Minutes editor (#120): rich text or Markdown source. */
export type MinutesView = "rich" | "source";

/** When the own status line clears itself (profile, "Statustext entfernen"). */
export type StatusClear = "never" | "1h" | "4h" | "today" | "week";
export const statusClears: readonly StatusClear[] = ["never", "1h", "4h", "today", "week"];

/** Mic mode: open while unmuted, or push-to-talk. */
export type VoiceMode = "voice" | "ptt";

/** Push-to-talk key: KeyboardEvent.code, or side mouse button (4: back, 5: forward). */
export type PttBinding = { kind: "key"; code: string } | { kind: "mouse"; button: 4 | 5 };

/** Desktop notifications for new messages. */
export type NotifySetting = "mentions" | "all" | "off";

/** Screen share resolution (lib/share.ts); native: the screen's own. */
export type ShareResolution = "720p" | "1080p" | "1440p" | "native";

/** Screen share frame rate. */
export type ShareFps = 15 | 30 | 60;

/** Screen share codec; auto: hardware H.264, else hardware AV1, else VP8. */
export type ShareCodec = "auto" | "h264" | "vp8" | "vp9" | "av1";

/** Codec a share actually sends. */
export type SentCodec = Exclude<ShareCodec, "auto">;

/** Max quality of watched screens; auto: by window size. */
export type WatchQuality = "auto" | "high" | "medium" | "low";

/** User preferences, stored by the main process. */
export interface Settings {
  language: LanguageSetting;
  theme: ThemeSetting;
  status: StatusSetting;
  notify: NotifySetting;
  /** Build previews for sent links. */
  linkPreviews: boolean;
  /** Text emoticons become emoji on sending (lib/emoticons.ts). */
  emoticons: boolean;
  /** Show the current game to others (Bridge.currentGame). */
  shareGame: boolean;
  /** Own screen share. */
  shareResolution: ShareResolution;
  shareFps: ShareFps;
  shareAudio: boolean;
  shareCodec: ShareCodec;
  /** Encoder stats on own share preview. */
  shareStats: boolean;
  /** Watched screens: quality, sound. */
  watchQuality: WatchQuality;
  streamAudio: boolean;
  /** Own share preview keeps running in background. */
  previewInBackground: boolean;
  /** Desktop: closing the window hides to tray. */
  closeToTray: boolean;
  /** Android: WebView text zoom follows system font size. */
  followFontScale: boolean;
  /** Admins: show administration UI; off: member view. */
  adminMode: boolean;
  /** Mic muted by hand; voice channels are joined muted. */
  micMuted: boolean;
  messageDensity: DensitySetting;
  minutesView: MinutesView;
  /** The last choice for clearing the status line; the next line clears the same way. */
  statusClear: StatusClear;
  /** Audio devices by deviceId; "": system default. */
  audioInput: string;
  audioOutput: string;
  /** Camera by deviceId; "": system default. */
  videoInput: string;
  echoCancellation: boolean;
  noiseSuppression: boolean;
  voiceMode: VoiceMode;
  /** null: no key set. */
  pttKey: PttBinding | null;
  /** Event sounds (docs/sounds.md); volume 0–100. */
  sounds: boolean;
  soundVolume: number;
  /** Collapsed sections of the channel and member lists. */
  collapsed: (SidebarGroup | MemberGroup)[];
  /** Muted sound events. */
  mutedSounds: string[];
  /** Members muted locally in voice. */
  mutedUsers: number[];
  /** Column widths and visibility. */
  layout: LayoutSetting;
}

export interface LayoutSetting {
  nav: number;
  members: number;
  voiceChat: number;
  navCollapsed: boolean;
  /** Member list hidden beside text channels (desktop). */
  membersHidden: boolean;
  /** Member list hidden beside the voice stage (desktop). */
  voiceMembersHidden: boolean;
  /** Voice chat hidden beside the stage (desktop). */
  voiceChatHidden: boolean;
  /** Split view: share above the splitter (0–1). */
  stageSplit: number;
}

/** Voice stage with minutes: split, video only, or minutes only. */
export type StageView = "split" | "video" | "minutes";
/** Default share above the splitter. */
export const stageSplitInitial = 0.42;

/** Draggable column bounds and defaults (CSS pixels). */
export const layoutLimits = {
  nav: { min: 200, max: 480, initial: 248 },
  members: { min: 180, max: 420, initial: 248 },
  voiceChat: { min: 280, max: 720, initial: 400 },
} as const;

/** Sidebar sections. */
export type SidebarGroup = "direct" | "text" | "voice";
export const sidebarGroups: readonly SidebarGroup[] = ["direct", "text", "voice"];

/** Member list sections. */
export type MemberGroup = "online" | "offline";
export const memberGroups: readonly MemberGroup[] = ["online", "offline"];

export const defaultSettings: Settings = {
  language: "system",
  theme: "system",
  status: "auto",
  notify: "mentions",
  linkPreviews: true,
  emoticons: true,
  shareGame: false,
  shareResolution: "1080p",
  shareFps: 30,
  shareAudio: false,
  shareCodec: "auto",
  shareStats: false,
  watchQuality: "auto",
  streamAudio: true,
  previewInBackground: false,
  closeToTray: true,
  adminMode: false,
  micMuted: false,
  followFontScale: true,
  messageDensity: "compact",
  minutesView: "rich",
  statusClear: "today",
  audioInput: "",
  audioOutput: "",
  videoInput: "",
  echoCancellation: true,
  noiseSuppression: true,
  voiceMode: "voice",
  pttKey: null,
  sounds: true,
  soundVolume: 60,
  collapsed: [],
  mutedSounds: [],
  mutedUsers: [],
  layout: {
    nav: layoutLimits.nav.initial,
    members: layoutLimits.members.initial,
    voiceChat: layoutLimits.voiceChat.initial,
    navCollapsed: false,
    membersHidden: false,
    voiceMembersHidden: false,
    voiceChatHidden: false,
    stageSplit: stageSplitInitial,
  },
};

export const shareResolutions: readonly ShareResolution[] = ["720p", "1080p", "1440p", "native"];
export const shareFpsChoices: readonly ShareFps[] = [15, 30, 60];
export const shareCodecs: readonly ShareCodec[] = ["auto", "h264", "vp8", "vp9", "av1"];
export const watchQualities: readonly WatchQuality[] = ["auto", "high", "medium", "low"];

/** Page fetched for a link preview: final URL and capped head HTML. */
export interface FetchedPage {
  url: string;
  html: string;
}

/** An image fetched for a link preview. */
export interface FetchedImage {
  type: string;
  data: Uint8Array;
}

/** Android 17 local-network permission state for voice. */
export type LocalNetworkState = "notNeeded" | "granted" | "ask";

/** Android ongoing call notification, localized. */
export interface CallNotice {
  title: string;
  text: string;
  /** null: no mute button. */
  muteLabel: string | null;
  leaveLabel: string;
  /** Call start (epoch ms). */
  since: number;
  /** Screen share notification with stop button. */
  share: { title: string; text: string; stopLabel: string } | null;
}

/** Message notification buttons, localized (Android). */
export interface NotifyActions {
  reply: string;
  /** Placeholder of the reply field. */
  replyHint: string;
  /** "Mark as read"; null: none (DMs). */
  read: string | null;
}

/** Pressed message notification button (Android). */
/** A message notification's channel; channel ids repeat across servers (#135). */
export interface NotificationTarget {
  server: string;
  channel: number;
}

/** NotificationTarget.channel of the waiting-accounts notification (admins); channel ids start at 1. */
export const pendingTarget = 0;

export type NotificationAction =
  | ({ kind: "reply"; text: string } & NotificationTarget)
  | ({ kind: "read" } & NotificationTarget);

/** Call notification button. */
export type CallAction = "mute" | "leave" | "stopShare";

/** Tray icon state, localized (src/main/tray.ts). */
export interface TrayState {
  tooltip: string;
  /** Status badge (invisible: ring); null: signed out. */
  badge: "online" | "idle" | "dnd" | "invisible" | null;
  /** Unread notified messages: dot on the icon. */
  unread: boolean;
  /** Chosen status; null: signed out. */
  status: StatusSetting | null;
  statuses: { id: StatusSetting; label: string }[];
  /** Current voice channel, if any. */
  call: { channel: string; micOn: boolean; deafened: boolean; canSpeak: boolean } | null;
  labels: { show: string; status: string; mute: string; deafen: string; leave: string; quit: string };
}

/** Tray menu click handled by the renderer. */
export type TrayAction =
  | { kind: "show" }
  | { kind: "quit" }
  | { kind: "status"; status: StatusSetting }
  | { kind: "mute" }
  | { kind: "deafen" }
  | { kind: "leave" };

/** Attach dialog file filter and "all files" label. */
export interface PickFilter {
  name: string;
  extensions: string[];
  all: string;
}

/** Picked file; data null when over the size limit. */
export interface PickedFile {
  name: string;
  type: string;
  size: number;
  data: Uint8Array | null;
}

/** App audio availability for screen share, with reason. */
export interface AppAudioStatus {
  available: boolean;
  problem: string | null;
}

/** Program playing sound, shareable with a screen share (Linux). */
export interface AppAudioSource {
  pid: number;
  name: string;
  binary: string;
}

/** API exposed to the renderer as `window.palaver`. */
export interface Bridge {
  /** Node's platform name; "web" in a browser (client/src/web/bridge.ts). */
  platform: NodeJS.Platform | "web";
  versions: { app: string; electron: string; chrome: string; node: string; v8: string };
  arch: string;
  /** OS release, e.g. "6.8.0" (Linux kernel) or "15.3.1" (macOS). */
  osVersion: string;
  /** Stored sign-ins, one per server, in the order of the server rail. */
  loadSessions(): Promise<StoredSession[]>;
  /** Replaces all stored sign-ins; [] signs out everywhere. */
  saveSessions(sessions: StoredSession[]): Promise<void>;
  /** Brings the window to the front. */
  focusWindow(): Promise<void>;
  /** Seconds since the last system-wide input. */
  idleSeconds(): Promise<number>;
  /** Desktop: system-wide idle, lock and sleep. */
  systemIdle?: {
    /** Whether the screen is locked. */
    locked(): Promise<boolean>;
    /** Screen lock or sleep. */
    onAway(handler: () => void): () => void;
  };
  /** Current game (main/games.ts); null: none. */
  currentGame?: () => Promise<string | null>;
  /** How the sessions are stored. */
  sessionStorage(): Promise<SessionStorageInfo>;
  /** Lists shareable screens and windows (Wayland: system picker). */
  listScreenSources(): Promise<ScreenSource[]>;
  /** Source for the next getDisplayMedia call. */
  selectScreenSource(id: string): Promise<void>;
  openExternal(url: string): Promise<void>;
  /** scrypt (N = 2^17, r = 8, p = 1): master key (docs/e2ee.md). */
  scrypt(password: string, salt: Uint8Array): Promise<Uint8Array>;
  /** Save a text file; false if cancelled. */
  saveTextFile(defaultName: string, content: string): Promise<boolean>;
  /** Save a file; false if cancelled. */
  saveFile(defaultName: string, content: Uint8Array): Promise<boolean>;
  /** Desktop: system file picker in the last used folder; null if cancelled. */
  pickFiles?(filter: PickFilter, maxBytes: number): Promise<PickedFile[] | null>;
  copyText(text: string): Promise<void>;
  /** Desktop: clipboard command on the focused element (context menu of text). */
  editCommand?(command: EditCommand): Promise<void>;
  /** Host certificate seen this run, if any. */
  certificate(host: string): Promise<CertificateInfo | null>;
  /** OS preferred languages (BCP 47), most preferred first. */
  systemLanguages: string[];
  loadSettings(): Promise<Settings>;
  /** Stores settings and applies the theme. */
  saveSettings(settings: Settings): Promise<void>;

  // Desktop only: tray (src/main/tray.ts).

  /** Whether tray icons are shown (Linux: StatusNotifier host). */
  trayAvailable?: () => Promise<boolean>;
  /** Shows or updates the tray icon and its menu. */
  setTray?: (state: TrayState) => Promise<void>;
  /** Tray menu clicks; returns unsubscribe. */
  onTrayAction?: (handler: (action: TrayAction) => void) => () => void;
  /** Global push-to-talk key (Wayland: GlobalShortcuts portal); null: stop; false: unavailable. */
  setPushToTalk?: (key: PttBinding | null, description?: string) => Promise<boolean>;
  /** Push-to-talk down (true) or up (false); returns unsubscribe. */
  onPushToTalk?: (handler: (down: boolean) => void) => () => void;
  /** Newer version installed; returns unsubscribe. */
  onUpdateInstalled?: (handler: () => void) => () => void;
  /** Desktop: quitting; handler awaited up to 6 s. */
  onQuitting?: (handler: () => Promise<void>) => () => void;
  /** Quits and starts the installed version. */
  restart?: () => Promise<void>;
  /** Desktop: window shape, compact (content size, CSS pixels) or main (saved size). */
  windowShape?: (shape: WindowShape) => Promise<void>;

  // Web only (client/src/web/bridge.ts).

  /** Server of this client (page origin). */
  server?: string;
  /** OS for display when no Node platform name fits, e.g. "Xbox Series X" (client/src/xbox/bridge.ts). */
  osLabel?: string;
  /** Browser's OS as Node platform name; undefined if unknown. */
  os?: NodeJS.Platform;
  /** False: no screen capture. */
  canShareScreen?: boolean;
  /** False: no camera. */
  canUseCamera?: boolean;
  /** Whether a screen share can carry sound. */
  canShareAudio?: boolean;
  /** Linux/PipeWire: one program's sound with a screen share; start returns false on failure. */
  appAudio?: {
    available(): Promise<AppAudioStatus>;
    sources(): Promise<AppAudioSource[]>;
    /** PID of a shared window; null if unknown. */
    windowPid(sourceId: string): Promise<number | null>;
    start(pid: number): Promise<boolean>;
    stop(): Promise<void>;
  };

  /** Desktop (Linux, macOS): event sounds via system player (main/sounds.ts), kept per server; false: not played; output null: default. */
  storeSound?: (server: string, event: string, version: number, wav: Uint8Array) => Promise<boolean>;
  playSound?: (server: string, event: string, version: number, volume: number, output: string | null) => Promise<boolean>;

  // Link previews: public http(s) only, size and time capped.

  /** Page behind a link, or null. */
  fetchPage?: (url: string) => Promise<FetchedPage | null>;
  /** Preview image (JPEG, PNG, WebP, GIF, AVIF), or null. */
  fetchImage?: (url: string) => Promise<FetchedImage | null>;

  // Android only (client/src/android/bridge.ts).

  /** Whether the hosts need the local-network permission. */
  localNetwork?: (hosts: string[]) => Promise<LocalNetworkState>;
  /** Scans a QR code with Google's code scanner; null if cancelled (sign-in of another device, lib/device-link.ts). */
  scanQrCode?: () => Promise<string | null>;
  /** Requests local-network permission; true if granted. */
  requestLocalNetwork?: () => Promise<boolean>;
  /** Android: orientation of the next fullscreen view; call before requestFullscreen. */
  fullscreenOrientation?: (orientation: "landscape" | "free") => Promise<void>;
  /** Requests notification permission; true if granted. */
  requestNotifications?: () => Promise<boolean>;
  /** Web: notification permission ("default": not asked). */
  notificationPermission?: () => "granted" | "denied" | "default";
  /** Shows or updates the call notification; null removes it. */
  callState?: (notice: CallNotice | null) => Promise<void>;
  /** Native message notification; tap: onOpenChannel. */
  notify?: (target: NotificationTarget, title: string, body: string, actions?: NotifyActions) => Promise<void>;
  /** Message notification buttons; returns unsubscribe. */
  onNotificationAction?: (handler: (action: NotificationAction) => void) => () => void;
  /** Removes a channel's notification. */
  clearNotification?: (target: NotificationTarget) => Promise<void>;
  /** Channel of the notification that started the app, once. */
  takeOpenChannel?: () => Promise<NotificationTarget | null>;
  /** Notification taps while running; returns unsubscribe. */
  onOpenChannel?: (handler: (target: NotificationTarget) => void) => () => void;
  /** Sign-in code link (palaver-join:) that started the app, once. */
  takeJoinLink?: () => Promise<string | null>;
  /** Sign-in code links while running; returns unsubscribe. */
  onJoinLink?: (handler: (link: string) => void) => () => void;
  /** App left the screen (true) or came back; the camera pauses meanwhile. */
  onBackground?: (handler: (hidden: boolean) => void) => () => void;
  /** Call notification buttons; returns unsubscribe. */
  onCallAction?: (handler: (action: CallAction) => void) => () => void;
  /** Captures the screen; null if declined; onEnded: stopped by the system. */
  captureScreen?: (onEnded: () => void, size?: { maxSide: number; fps: number }) => Promise<MediaStreamTrack | null>;
  stopScreenCapture?: () => Promise<void>;

  // Xbox only (client/src/xbox/bridge.ts).

  /** Controller actions (the console's gamepad keydown codes); returns unsubscribe. */
  onGamepad?: (handler: (action: GamepadAction) => void) => () => void;
}

/**
 * Controller action (Bridge.onGamepad): stick or D-pad, A, B, X, Menu, View, bumpers.
 * The Gamepad API does not work in WebView2 (WebView2Feedback#4366).
 */
export type GamepadAction =
  | "up"
  | "down"
  | "left"
  | "right"
  | "accept"
  | "back"
  | "menu"
  | "pageUp"
  | "pageDown"
  /** X: to the stream tiles. */
  | "stage"
  /** View: to the channel list (Microsoft's TV guidance: View opens the navigation). */
  | "nav";

/** Window shape (Bridge.windowShape). */
export type WindowShape = { kind: "main" } | { kind: "compact"; width: number; height: number };

/** IPC channel names. */
export const Channel = {
  loadSessions: "sessions:load",
  saveSessions: "sessions:save",
  sessionStorage: "session:storage",
  idleSeconds: "system:idle",
  systemLocked: "system:locked",
  systemAway: "system:away",
  currentGame: "system:game",
  focusWindow: "window:focus",
  windowShape: "window:shape",
  listScreenSources: "screen:list",
  selectScreenSource: "screen:select",
  openExternal: "shell:open-external",
  scrypt: "crypto:scrypt",
  saveTextFile: "file:save-text",
  saveFile: "file:save",
  pickFiles: "file:pick",
  quitting: "app:quitting",
  quitReady: "app:quit-ready",
  appAudioAvailable: "app-audio:available",
  appAudioSources: "app-audio:sources",
  appAudioWindowPid: "app-audio:window-pid",
  appAudioStart: "app-audio:start",
  appAudioStop: "app-audio:stop",
  storeSound: "sound:store",
  playSound: "sound:play",
  copyText: "clipboard:write",
  editCommand: "edit:command",
  certificate: "tls:certificate",
  loadSettings: "settings:load",
  saveSettings: "settings:save",
  fetchPage: "preview:page",
  fetchImage: "preview:image",
  trayAvailable: "tray:available",
  setTray: "tray:set",
  trayAction: "tray:action",
  setPushToTalk: "ptt:set",
  pushToTalk: "ptt:state",
  updateInstalled: "update:installed",
  restart: "app:restart",
} as const;
