// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Vite plugin: trims emojibase compact data to the fields lib/emoji.ts reads.
import type { Plugin } from "vite";

interface Compact {
  group?: number;
  label: string;
  order?: number;
  tags?: string[];
  unicode: string;
}

/** Skin tone and hair parts (emojibase group 2). */
const componentGroup = 2;

export function emojiData(): Plugin {
  return {
    name: "palaver-emoji-data",
    enforce: "pre",
    transform(code, id) {
      if (!/emojibase-data[\\/](de|en)[\\/]compact\.json$/.test(id)) return null;
      const all = JSON.parse(code) as Compact[];
      const kept = all
        .filter((e) => e.group !== undefined && e.group !== componentGroup)
        .map(({ group, label, order, tags, unicode }) => ({ group, label, order, tags, unicode }));
      return { code: JSON.stringify(kept), map: null };
    },
  };
}
