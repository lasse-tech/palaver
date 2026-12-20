// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Formatting of dates, durations and numbers in the UI language.

import { i18n, t } from "./i18n.svelte";

export function dateTime(value: string | number | Date): string {
  const date = value instanceof Date ? value : new Date(value);
  return new Intl.DateTimeFormat(i18n.locale, { dateStyle: "medium", timeStyle: "medium" }).format(date);
}

/** Date and time without seconds: "25.10.26, 14:00". */
export function shortDateTime(value: string | number | Date): string {
  const date = value instanceof Date ? value : new Date(value);
  return new Intl.DateTimeFormat(i18n.locale, { dateStyle: "short", timeStyle: "short" }).format(date);
}

/** "2 T 3 Std 4 Min" / "2 d 3 h 4 min". */
export function duration(ms: number): string {
  const minutes = Math.max(0, Math.floor(ms / 60_000));
  return t("unit.duration", {
    d: Math.floor(minutes / 1440),
    h: Math.floor((minutes % 1440) / 60),
    m: minutes % 60,
  });
}

/** Seconds with a sign and one decimal: "+0,3 s". */
export function signedSeconds(ms: number): string {
  const n = new Intl.NumberFormat(i18n.locale, { signDisplay: "always", maximumFractionDigits: 1 }).format(ms / 1000);
  return t("unit.seconds", { n });
}

/** A whole percentage in the UI language: "42 %" with a protected space / "42%". */
export function percent(n: number): string {
  return new Intl.NumberFormat(i18n.locale, { style: "percent", maximumFractionDigits: 0 }).format(n / 100);
}

/** Node's platform names as people know them. */
export function platformName(platform: string): string {
  const names: Record<string, string> = {
    android: "Android",
    darwin: "macOS",
    linux: "Linux",
    win32: "Windows",
    windows: "Windows",
  };
  return names[platform] ?? platform;
}

/** An unread count for a badge: "99+" from 100 on. */
export function unreadLabel(count: number): string {
  return count >= 100 ? "99+" : String(count);
}
