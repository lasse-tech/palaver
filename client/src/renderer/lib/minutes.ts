// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Voice channel minutes (#120): templates and export.

import type { Locale } from "./i18n.svelte";

export type MinutesTemplate = "board" | "blank";
export const minutesTemplates: readonly MinutesTemplate[] = ["board", "blank"];

export function day(d: Date, locale: Locale): string {
  return d.toLocaleDateString(locale === "de" ? "de-DE" : "en-GB", { day: "2-digit", month: "2-digit", year: "numeric" });
}

export function clock(d: Date, locale: Locale): string {
  return d.toLocaleTimeString(locale === "de" ? "de-DE" : "en-GB", { hour: "2-digit", minute: "2-digit" });
}

/** The template's Markdown, dated. */
export function templateText(template: MinutesTemplate, now: Date, locale: Locale): string {
  if (template === "blank") return "";
  const date = day(now, locale);
  const time = clock(now, locale);
  if (locale === "de") {
    return [
      `# Vorstandssitzung ${date}`,
      "",
      "**Anwesend:** ",
      "**Protokoll:** ",
      `**Beginn:** ${time}`,
      "",
      "## Tagesordnung",
      "",
      "1. Begrüßung und Feststellung der Beschlussfähigkeit",
      "2. Genehmigung des letzten Protokolls",
      "3. ",
      "4. Verschiedenes",
      "",
      "## Beschlüsse",
      "",
      "- ",
      "",
      "## Aufgaben",
      "",
      "- [ ] ",
      "",
      "**Ende:** ",
      "",
    ].join("\n");
  }
  return [
    `# Board meeting ${date}`,
    "",
    "**Present:** ",
    "**Minutes:** ",
    `**Start:** ${time}`,
    "",
    "## Agenda",
    "",
    "1. Welcome and quorum",
    "2. Approval of the last minutes",
    "3. ",
    "4. Any other business",
    "",
    "## Decisions",
    "",
    "- ",
    "",
    "## Tasks",
    "",
    "- [ ] ",
    "",
    "**End:** ",
    "",
  ].join("\n");
}

/** A file name for the export: "protokoll-2026-09-29-1902.md". */
export function minutesFileName(startedAt: Date, locale: Locale): string {
  const d = startedAt;
  const pad = (n: number): string => String(n).padStart(2, "0");
  const stamp = `${String(d.getFullYear())}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}-${pad(d.getHours())}${pad(d.getMinutes())}`;
  return `${locale === "de" ? "protokoll" : "minutes"}-${stamp}.md`;
}

/** Saves the minutes as a Markdown file via the bridge's save dialog. */
export function saveMinutes(text: string, startedAt: Date, locale: Locale): Promise<boolean> {
  return window.palaver.saveFile(minutesFileName(startedAt, locale), new TextEncoder().encode(text));
}

/** A line that starts a block of its own: heading, list item, quote, table row, fence, rule. */
const blockStart = /^\s*(#{1,6}\s|[-*+]\s|\d+[.)]\s|>|\||```|~~~|(-{3,}|\*{3,}|_{3,})\s*$)/;

/** The minutes line for line: hard breaks between consecutive text lines, code blocks unchanged. */
export function withLineBreaks(markdown: string): string {
  const lines = markdown.split("\n");
  let fenced = false;
  return lines
    .map((line, i) => {
      if (/^\s*(```|~~~)/.test(line)) fenced = !fenced;
      const next = lines[i + 1];
      if (fenced || next === undefined || !line.trim() || !next.trim()) return line;
      if (/^\s*#{1,6}\s/.test(line) || /^\s*(```|~~~|\|)/.test(line) || blockStart.test(next) || / {2}$|\\$/.test(line)) return line;
      return `${line.replace(/\s+$/, "")}  `;
    })
    .join("\n");
}
