// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { LanguageSetting } from "../../shared/bridge";
import { de, type Key } from "./i18n/de";
import { en } from "./i18n/en";

export type { Key };

export type Locale = "de" | "en";

const catalogues: Record<Locale, Record<Key, string>> = { de, en };

/** First supported system language; else English. */
function systemLocale(languages: readonly string[]): Locale {
  for (const tag of languages) {
    const base = tag.toLowerCase().split(/[-_]/)[0];
    if (base === "de" || base === "en") return base;
  }
  return "en";
}

class I18n {
  locale = $state<Locale>("de");

  apply(setting: LanguageSetting): void {
    this.locale = setting === "system" ? systemLocale(window.palaver.systemLanguages) : setting;
    document.documentElement.lang = this.locale;
  }
}

export const i18n = new I18n();

/** Translates a key, filling `{name}` placeholders from params. Reactive on the locale. */
export function t(key: Key, params: Record<string, string | number> = {}): string {
  return catalogues[i18n.locale][key].replace(/\{(\w+)\}/g, (whole, name: string) => {
    const v = params[name];
    return v === undefined ? whole : String(v);
  });
}

export function isKey(key: string): key is Key {
  return key in de;
}
