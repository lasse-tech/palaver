// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Parses stored settings (settings.json, SharedPreferences, localStorage); unknown or missing: default.

import {
  type DensitySetting,
  defaultSettings,
  type LanguageSetting,
  type MinutesView,
  statusClears,
  type NotifySetting,
  type PttBinding,
  shareCodecs,
  type ShareFps,
  shareFpsChoices,
  type ShareResolution,
  shareResolutions,
  layoutLimits,
  stageSplitInitial,
  type LayoutSetting,
  type Settings,
  memberGroups,
  sidebarGroups,
  type StatusSetting,
  type ThemeSetting,
  type VoiceMode,
  watchQualities,
} from "./bridge";

const languages: readonly LanguageSetting[] = ["system", "de", "en"];
const themes: readonly ThemeSetting[] = ["system", "light", "dark", "office", "neon"];
const statuses: readonly StatusSetting[] = ["auto", "idle", "dnd", "invisible"];
const notifies: readonly NotifySetting[] = ["mentions", "all", "off"];
const densities: readonly DensitySetting[] = ["compact", "normal"];
const voiceModes: readonly VoiceMode[] = ["voice", "ptt"];
const minutesViews: readonly MinutesView[] = ["rich", "source"];

function oneOf<T extends string>(value: unknown, allowed: readonly T[], fallback: T): T {
  return allowed.find((a) => a === value) ?? fallback;
}

/** Stored settings (JSON), with anything unknown or missing replaced by the default. */
export function cleanSettings(json: string | null): Settings {
  let raw: Record<string, unknown> = {};
  try {
    const parsed: unknown = JSON.parse(json ?? "{}");
    if (typeof parsed === "object" && parsed !== null) raw = parsed as Record<string, unknown>;
  } catch {
    // Unreadable: defaults.
  }
  return {
    ...defaultSettings,
    language: oneOf(raw.language, languages, defaultSettings.language),
    theme: oneOf(raw.theme, themes, defaultSettings.theme),
    status: oneOf(raw.status, statuses, defaultSettings.status),
    notify: oneOf(raw.notify, notifies, defaultSettings.notify),
    ...shareQuality(raw),
    watchQuality: oneOf(raw.watchQuality, watchQualities, defaultSettings.watchQuality),
    shareAudio: typeof raw.shareAudio === "boolean" ? raw.shareAudio : defaultSettings.shareAudio,
    shareCodec: oneOf(raw.shareCodec, shareCodecs, defaultSettings.shareCodec),
    shareStats: typeof raw.shareStats === "boolean" ? raw.shareStats : defaultSettings.shareStats,
    streamAudio: typeof raw.streamAudio === "boolean" ? raw.streamAudio : defaultSettings.streamAudio,
    previewInBackground:
      typeof raw.previewInBackground === "boolean" ? raw.previewInBackground : defaultSettings.previewInBackground,
    linkPreviews: typeof raw.linkPreviews === "boolean" ? raw.linkPreviews : defaultSettings.linkPreviews,
    emoticons: typeof raw.emoticons === "boolean" ? raw.emoticons : defaultSettings.emoticons,
    shareGame: typeof raw.shareGame === "boolean" ? raw.shareGame : defaultSettings.shareGame,
    closeToTray: typeof raw.closeToTray === "boolean" ? raw.closeToTray : defaultSettings.closeToTray,
    adminMode: typeof raw.adminMode === "boolean" ? raw.adminMode : defaultSettings.adminMode,
    micMuted: typeof raw.micMuted === "boolean" ? raw.micMuted : defaultSettings.micMuted,
    followFontScale: typeof raw.followFontScale === "boolean" ? raw.followFontScale : defaultSettings.followFontScale,
    messageDensity: oneOf(raw.messageDensity, densities, defaultSettings.messageDensity),
    minutesView: oneOf(raw.minutesView, minutesViews, defaultSettings.minutesView),
    statusClear: oneOf(raw.statusClear, statusClears, defaultSettings.statusClear),
    audioInput: typeof raw.audioInput === "string" ? raw.audioInput : defaultSettings.audioInput,
    audioOutput: typeof raw.audioOutput === "string" ? raw.audioOutput : defaultSettings.audioOutput,
    videoInput: typeof raw.videoInput === "string" ? raw.videoInput : defaultSettings.videoInput,
    echoCancellation:
      typeof raw.echoCancellation === "boolean" ? raw.echoCancellation : defaultSettings.echoCancellation,
    noiseSuppression:
      typeof raw.noiseSuppression === "boolean" ? raw.noiseSuppression : defaultSettings.noiseSuppression,
    voiceMode: oneOf(raw.voiceMode, voiceModes, defaultSettings.voiceMode),
    pttKey: pttBinding(raw.pttKey),
    sounds: typeof raw.sounds === "boolean" ? raw.sounds : defaultSettings.sounds,
    soundVolume:
      typeof raw.soundVolume === "number" && raw.soundVolume >= 0 && raw.soundVolume <= 100
        ? Math.round(raw.soundVolume)
        : defaultSettings.soundVolume,
    layout: layout(raw.layout),
    // Known event names only.
    mutedSounds: Array.isArray(raw.mutedSounds)
      ? [...new Set(raw.mutedSounds.filter((e): e is string => typeof e === "string" && /^[a-z-]{1,40}$/.test(e)))].slice(0, 64)
      : defaultSettings.mutedSounds,
    mutedUsers: Array.isArray(raw.mutedUsers)
      ? [...new Set(raw.mutedUsers.filter((id): id is number => Number.isSafeInteger(id) && (id as number) > 0))].slice(0, 500)
      : defaultSettings.mutedUsers,
    collapsed: Array.isArray(raw.collapsed)
      ? [...sidebarGroups, ...memberGroups].filter((g) => (raw.collapsed as unknown[]).includes(g))
      : defaultSettings.collapsed,
  };
}

/** The former presets (shareQuality) as resolution and frame rate. */
const formerQualities: Record<string, [ShareResolution, ShareFps]> = {
  saver: ["720p", 15],
  standard: ["1080p", 30],
  sharp: ["1440p", 30],
  fast: ["720p", 60],
  smooth: ["1080p", 60],
};

/** Stored resolution and frame rate; else from the former preset. */
function shareQuality(raw: Record<string, unknown>): Pick<Settings, "shareResolution" | "shareFps"> {
  const former = typeof raw.shareQuality === "string" ? formerQualities[raw.shareQuality] : undefined;
  const [resolution, fps] = former ?? [defaultSettings.shareResolution, defaultSettings.shareFps];
  return {
    shareResolution: oneOf(raw.shareResolution, shareResolutions, resolution),
    shareFps: shareFpsChoices.find((f) => f === raw.shareFps) ?? fps,
  };
}

/** Stored column widths, each within its bounds; defaults where missing. */
function layout(raw: unknown): LayoutSetting {
  const r = typeof raw === "object" && raw !== null ? (raw as Record<string, unknown>) : {};
  const width = (key: keyof typeof layoutLimits): number => {
    const v = r[key];
    const { min, max, initial } = layoutLimits[key];
    return typeof v === "number" && Number.isFinite(v) ? Math.round(Math.min(max, Math.max(min, v))) : initial;
  };
  return {
    nav: width("nav"),
    members: width("members"),
    voiceChat: width("voiceChat"),
    navCollapsed: r.navCollapsed === true,
    membersHidden: r.membersHidden === true,
    voiceMembersHidden: r.voiceMembersHidden === true,
    voiceChatHidden: r.voiceChatHidden === true,
    stageSplit:
      typeof r.stageSplit === "number" && Number.isFinite(r.stageSplit)
        ? Math.min(0.9, Math.max(0.1, r.stageSplit))
        : stageSplitInitial,
  };
}

/** A stored push-to-talk key, or null if it is missing or malformed. */
function pttBinding(raw: unknown): PttBinding | null {
  if (typeof raw !== "object" || raw === null) return null;
  const b = raw as Record<string, unknown>;
  if (b.kind === "key" && typeof b.code === "string" && /^[A-Za-z0-9]{1,24}$/.test(b.code)) {
    return { kind: "key", code: b.code };
  }
  if (b.kind === "mouse" && (b.button === 4 || b.button === 5)) return { kind: "mouse", button: b.button };
  return null;
}
