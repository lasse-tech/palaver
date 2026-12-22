// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Message text: mentions (<@id> stored, "@Display Name" typed) and parsed Markdown (lib/markdown.ts).

import { type ParsedMessage, parseMessage } from "./markdown";

/** Mentionable member. */
export interface Mentionable {
  id: number;
  display_name: string;
  /** Bot account. */
  bot?: boolean;
  /** Title next to the name (components/ui/UserTitle). */
  title?: string;
}

/** Stored mention: account ID. */
const TOKEN = /<@(\d{1,18})>/g;

/** "@Display Name" to <@id> before sending; ambiguous names stay plain text. */
export function encodeMentions(text: string, members: readonly Mentionable[]): string {
  let out = "";
  let i = 0;
  for (const r of mentionRanges(text, members)) {
    out += `${text.slice(i, r.start)}<@${String(r.id)}>`;
    i = r.end;
  }
  return out + text.slice(i);
}

/** Mention range in a draft, end exclusive. */
export interface MentionRange {
  start: number;
  end: number;
  id: number;
}

/** Mentions in a draft as encodeMentions sends them; case-insensitive, longest name wins. */
export function mentionRanges(text: string, members: readonly Mentionable[]): MentionRange[] {
  const count = new Map<string, number>();
  for (const m of members) count.set(m.display_name.toLowerCase(), (count.get(m.display_name.toLowerCase()) ?? 0) + 1);
  const unique = members
    .filter((m) => m.display_name && count.get(m.display_name.toLowerCase()) === 1)
    .sort((a, b) => b.display_name.length - a.display_name.length);
  const out: MentionRange[] = [];
  let i = 0;
  while (i < text.length) {
    const before = i === 0 ? "" : text.charAt(i - 1);
    if (text.charAt(i) === "@" && !/[\p{L}\p{N}]/u.test(before)) {
      const lower = text.slice(i + 1).toLowerCase();
      // Prefix match.
      const hit = unique.find((m) => lower.startsWith(m.display_name.toLowerCase()));
      if (hit) {
        out.push({ start: i, end: i + 1 + hit.display_name.length, id: hit.id });
        i += 1 + hit.display_name.length;
        continue;
      }
    }
    i++;
  }
  return out;
}

/** <@id> to "@Display Name"; unknown accounts: "@" + gone, or <@id> if gone is null. */
export function decodeMentions(text: string, members: readonly Mentionable[], gone: string | null): string {
  return text.replace(TOKEN, (all, id: string) => {
    const name = members.find((m) => String(m.id) === id)?.display_name;
    if (name !== undefined) return `@${name}`;
    return gone === null ? all : `@${gone}`;
  });
}

export type Parsed = ParsedMessage;

/** Parse cache per member list. */
const cache = new WeakMap<readonly Mentionable[], Map<string, Parsed>>();
const cacheLimit = 5000;

/** Message as render blocks (lib/markdown.ts) and whether it mentions the user; cached, read-only. */
export function parse(text: string, members: readonly Mentionable[], meId: number): Parsed {
  let byText = cache.get(members);
  if (!byText) {
    byText = new Map();
    cache.set(members, byText);
  }
  const key = `${String(meId)}:${text}`;
  const hit = byText.get(key);
  if (hit) return hit;
  if (byText.size >= cacheLimit) byText.clear();
  const parsed = parseMessage(text, members, meId);
  byText.set(key, parsed);
  return parsed;
}
