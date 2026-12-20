// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Emoji data for the picker (components/EmojiPanel.svelte), lazy-loaded from emojibase; recent picks per device.

export interface Emoji {
  unicode: string;
  label: string;
  /** Lower-case label and tags for search. */
  search: string;
}

export interface EmojiGroup {
  key: string;
  label: string;
  emoji: Emoji[];
}

interface Compact {
  group?: number;
  label: string;
  order?: number;
  tags?: string[];
  unicode: string;
}

interface Messages {
  groups: { key: string; message: string; order: number }[];
}

/** Skin tone and hair components. */
const componentGroup = 2;

const cache = new Map<string, Promise<EmojiGroup[]>>();

/** Emoji by group, Unicode order, names in the UI language. */
export function emojiGroups(language: "de" | "en"): Promise<EmojiGroup[]> {
  let job = cache.get(language);
  if (!job) {
    job = load(language);
    cache.set(language, job);
  }
  return job;
}

async function load(language: "de" | "en"): Promise<EmojiGroup[]> {
  const [data, messages] =
    language === "de"
      ? await Promise.all([import("emojibase-data/de/compact.json"), import("emojibase-data/de/messages.json")])
      : await Promise.all([import("emojibase-data/en/compact.json"), import("emojibase-data/en/messages.json")]);
  const list = data.default as Compact[];
  const groups = (messages.default as Messages).groups
    .filter((g) => g.order !== componentGroup)
    .sort((a, b) => a.order - b.order)
    .map((g) => ({
      order: g.order,
      key: g.key,
      // Capitalize group name.
      label: g.message.charAt(0).toUpperCase() + g.message.slice(1),
      emoji: [] as (Emoji & { order: number })[] }));
  for (const e of list) {
    const group = groups.find((g) => g.order === e.group);
    if (!group) continue;
    group.emoji.push({
      unicode: e.unicode,
      label: e.label,
      search: [e.label, ...(e.tags ?? [])].join(" ").toLowerCase(),
      order: e.order ?? 0,
    });
  }
  return groups.map((g) => ({
    key: g.key,
    label: g.label,
    emoji: g.emoji.sort((a, b) => a.order - b.order).map(({ unicode, label, search }) => ({ unicode, label, search })),
  }));
}

const recentKey = "palaver.recentEmoji";
const recentMax = 24;

/** Recently picked emoji on this device, newest first. */
export function recentEmoji(): string[] {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(recentKey) ?? "[]");
    return Array.isArray(v) ? v.filter((e): e is string => typeof e === "string").slice(0, recentMax) : [];
  } catch {
    return [];
  }
}

export function rememberEmoji(unicode: string): void {
  try {
    const next = [unicode, ...recentEmoji().filter((e) => e !== unicode)].slice(0, recentMax);
    localStorage.setItem(recentKey, JSON.stringify(next));
  } catch {
    // Storage unavailable: no recent row.
  }
}

/** Name piece: text or a run of emoji. */
export interface Run {
  text: string;
  emoji: boolean;
}

const words = new Intl.Segmenter();
const pictographic = /\p{Extended_Pictographic}|\p{Regional_Indicator}|⃣/u;
/** Single pictograph with default text presentation (needs U+FE0F). */
const bare = /^\p{Extended_Pictographic}$/u;

/** Splits a name into text and emoji (components/ui/EmojiText.svelte); adds U+FE0F to lone pictographs. */
export function emojiRuns(text: string): Run[] {
  const runs: Run[] = [];
  for (const { segment } of words.segment(text)) {
    const emoji = pictographic.test(segment);
    const shown = emoji && bare.test(segment) ? `${segment}️` : segment;
    const last = runs.at(-1);
    if (last && !emoji && !last.emoji) last.text += shown;
    else runs.push({ text: shown, emoji });
  }
  return runs;
}
