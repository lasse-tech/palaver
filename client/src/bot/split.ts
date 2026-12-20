// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Splits Markdown into parts of at most `max` characters: at blank lines, line ends, or within a line.
// Code blocks cut in two are closed and reopened with their info string.

const fence = /^ {0,3}(`{3,}|~{3,})\s*([^`]*)$/;

interface Line {
  text: string;
  /** The opening fence (with info string) of the code block the line is in, "" outside one. */
  code: string;
  /** The line closes that code block. */
  closes: boolean;
}

function scan(markdown: string): Line[] {
  const out: Line[] = [];
  let code = "";
  let marker = "";
  for (const text of markdown.split("\n")) {
    const m = fence.exec(text);
    if (code === "") {
      if (m) {
        marker = m[1] ?? "```";
        code = text.trim();
      }
      out.push({ text, code, closes: false });
    } else {
      const closes = !!m && (m[2] ?? "") === "" && (m[1] ?? "").startsWith(marker);
      out.push({ text, code, closes });
      if (closes) code = "";
    }
  }
  return out;
}

/** Room kept for a fence reopened at the top of a part and one closing it. */
const fenceRoom = 2 * 24;

/** The parts, each non-empty and at most max characters (max well above fenceRoom). */
export function splitMarkdown(markdown: string, max: number): string[] {
  const text = markdown.replace(/\r\n?/g, "\n").trim();
  if (text === "") return [];
  if (text.length <= max) return [text];

  const budget = max - fenceRoom;
  const parts: string[] = [];
  let lines = scan(text);
  while (lines.length > 0) {
    // How many lines fit, and the last blank line outside code among them.
    let size = -1;
    let fit = 0;
    let gap = -1;
    for (const line of lines) {
      if (size + 1 + line.text.length > budget) break;
      size += 1 + line.text.length;
      if (line.code === "" && line.text.trim() === "") gap = fit;
      fit++;
    }
    if (fit === lines.length) {
      parts.push(join(lines));
      break;
    }
    if (fit === 0) {
      // One line longer than a whole part: cut the line itself.
      const [first, ...others] = lines;
      if (!first) break;
      parts.push(first.text.slice(0, budget));
      lines = [{ ...first, text: first.text.slice(budget) }, ...others];
      continue;
    }
    // Blank line if the part stays at least half full.
    const cut = gap > fit / 2 ? gap : fit;
    const head = lines.slice(0, cut);
    let rest = lines.slice(gap === cut ? cut + 1 : cut);
    const last = head[head.length - 1];
    let part = join(head);
    if (last && last.code !== "" && !last.closes) {
      part += `\n${closingFence(last.code)}`;
      rest = [{ text: last.code, code: last.code, closes: false }, ...rest];
    }
    if (part.trim() !== "") parts.push(part.trimEnd());
    while (rest[0]?.code === "" && rest[0].text.trim() === "") rest = rest.slice(1);
    lines = rest;
  }
  return parts;
}

function join(lines: Line[]): string {
  return lines.map((l) => l.text).join("\n");
}

/** The fence that closes an opening one ("```ts" → "```"). */
function closingFence(open: string): string {
  return /^ {0,3}(`+|~+)/.exec(open)?.[1] ?? "```";
}
