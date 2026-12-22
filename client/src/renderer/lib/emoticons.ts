// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Text emoticons to emoji on sending; only as a word of their own, never in code.

const table: Record<string, string> = {
  ":)": "🙂",
  ":-)": "🙂",
  ":(": "🙁",
  ":-(": "🙁",
  ":D": "😄",
  ":-D": "😄",
  ";)": "😉",
  ";-)": "😉",
  ":P": "😛",
  ":-P": "😛",
  ":p": "😛",
  ":-p": "😛",
  ":O": "😮",
  ":-O": "😮",
  ":o": "😮",
  ":'(": "😢",
  ":|": "😐",
  ":-|": "😐",
  ":/": "😕",
  ":-/": "😕",
  ":*": "😘",
  ":-*": "😘",
  "B)": "😎",
  "XD": "😆",
  "xD": "😆",
  "<3": "❤️",
  "</3": "💔",
};

const escaped = Object.keys(table)
  .sort((a, b) => b.length - a.length)
  .map((k) => k.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
const word = new RegExp(`(^|\\s)(${escaped.join("|")})(?=$|\\s)`, "g");
/** Code blocks and inline code stay as typed. */
const code = /(```[\s\S]*?(?:```|$)|`[^`\n]*`)/;

/** Text with its emoticons replaced by emoji. */
export function emojify(text: string): string {
  return text
    .split(code)
    .map((part, i) => (i % 2 === 1 ? part : part.replace(word, (_m, before: string, emo: string) => before + (table[emo] ?? emo))))
    .join("");
}
