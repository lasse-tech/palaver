// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { Api, Channel, MinutesInfo } from "./api";
import { i18n, t } from "./i18n.svelte";
import { clock, day, minutesFileName, saveMinutes, withLineBreaks } from "./minutes";
import { postMinutesFile } from "./minutes-post";
import type { MinutesSync } from "./minutes-sync.svelte";

export type MinutesExport = "download" | "copy" | "wiki" | "post";

/** A template's text for the minutes' start time. */
export function templateFor(info: MinutesInfo, template: (now: Date) => string): string {
  return template(new Date(info.started_at));
}

/** Posts the minutes into the channel's chat as a Markdown file; nothing if empty. */
export async function postMinutes(api: Api, c: Channel, userId: number, m: MinutesSync): Promise<void> {
  await m.flushNow();
  const text = withLineBreaks(m.text.toJSON());
  if (!text.trim()) return;
  const started = new Date(m.info.started_at);
  const now = new Date();
  const caption = t("minutes.postCaption", {
    date: day(started, i18n.locale),
    from: clock(started, i18n.locale),
    to: clock(now, i18n.locale),
  });
  await postMinutesFile(api, c, userId, text, minutesFileName(started, i18n.locale), caption);
}

/** Saves the minutes as a Markdown file. */
export async function downloadMinutes(m: MinutesSync): Promise<void> {
  await saveMinutes(withLineBreaks(m.text.toJSON()), new Date(m.info.started_at), i18n.locale);
}
