// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Language and theme settings; sets data-theme on <html> ("system" resolves to dark or light).

import { defaultSettings, type Settings } from "../../shared/bridge";
import { i18n } from "./i18n.svelte";

export type ResolvedTheme = "dark" | "light" | "office" | "neon";

/** Settings dialog areas: own, server, administration. */
export type SettingsArea =
  | "profile"
  | "security"
  | "general"
  | "appearance"
  | "audio"
  | "sounds"
  | "share"
  | "watch"
  | "advanced"
  | "device"
  | "server"
  | "connection"
  | "dogan"
  | "identity"
  | "afk"
  | "server-sounds"
  | "log"
  | "audit";

const prefersLight = window.matchMedia("(prefers-color-scheme: light)");

class SettingsStore {
  current = $state<Settings>({ ...defaultSettings });
  resolvedTheme = $state<ResolvedTheme>("dark");

  constructor() {
    this.applyTheme();
    // Re-apply on OS color scheme change.
    prefersLight.addEventListener("change", () => {
      this.applyTheme();
    });
  }

  async load(): Promise<void> {
    this.current = await window.palaver.loadSettings();
    i18n.apply(this.current.language);
    this.applyTheme();
  }

  async update(change: Partial<Settings>): Promise<void> {
    this.current = { ...this.current, ...change };
    i18n.apply(this.current.language);
    this.applyTheme();
    // Snapshot: IPC cannot clone proxies.
    await window.palaver.saveSettings($state.snapshot(this.current));
  }

  /** Toggles dark/light (Ctrl/Cmd+Shift+L); Office/Neon switch to dark. */
  toggleTheme(): Promise<void> {
    return this.update({ theme: this.resolvedTheme === "dark" ? "light" : "dark" });
  }

  private applyTheme(): void {
    const pref = this.current.theme;
    const system = prefersLight.matches ? "light" : "dark";
    this.resolvedTheme = pref === "system" ? system : pref;
    document.documentElement.dataset.theme = this.resolvedTheme;
  }
}

export const settings = new SettingsStore();
