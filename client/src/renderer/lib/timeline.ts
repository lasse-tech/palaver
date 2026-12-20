// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// A text channel's timeline: opened messages, reactions, quotes, grouping.

import type { Attachment, Message, MessageAuthor, Reaction } from "./api";
import { type ForwardInfo, openMessage, openReaction, openText, type Room } from "./content";
import type { SignatureState } from "./e2ee";
import { recentEmoji } from "./emoji";
import { t } from "./i18n.svelte";
import type { Keyring } from "./keyring.svelte";
import { plainText } from "./markdown";
import { type Mentionable, parse } from "./markup";
import type { LinkPreview } from "./preview";

/** Messages of one author within this span are grouped. */
const groupMs = 5 * 60 * 1000;

/** The message a reply answers, as the server sent it. */
export interface Quote {
  id: number;
  author: MessageAuthor | null;
  deleted: boolean;
  text: string | null;
}

/** One emoji under a message: who reacted, and the own reaction's id. */
export interface Chip {
  emoji: string;
  users: number[];
  mine: number | null;
}

export interface Shown {
  id: number;
  rev: number;
  author: Message["author"];
  at: Date;
  editedAt: Date | null;
  /** null: cannot be decrypted (no key). */
  text: string | null;
  /** Signature state (docs/e2ee.md, version 2). */
  signature: SignatureState;
  /** Preview of its first link, as the sender built it. */
  preview: LinkPreview | null;
  /** Forward origin, as the forwarder states it. */
  forward: ForwardInfo | null;
  quote: Quote | null;
  reactions: Chip[];
  /** Attached files the author signed (all of them in the landing channel). */
  files: Attachment[];
  /** Their ids as signed; kept on edit. null: not signed (landing channel). */
  fileIds: number[] | null;
  raw: Message;
}

/** Signature state label (valid shows nothing). */
export const signatureLabel = {
  valid: "text.signature.unverified",
  unverified: "text.signature.unverified",
  unsigned: "text.signature.unsigned",
  invalid: "text.signature.invalid",
} as const;

export const signatureHint = {
  valid: "text.signature.unverifiedHint",
  unverified: "text.signature.unverifiedHint",
  unsigned: "text.signature.unsignedHint",
  invalid: "text.signature.invalidHint",
} as const;

export async function decode(ring: Keyring, room: Room, meId: number, m: Message): Promise<Shown> {
  const q = m.reply_to;
  const opened = await openMessage(ring, room, m);
  return {
    id: m.id,
    rev: m.rev,
    author: m.author,
    at: new Date(m.created_at),
    editedAt: m.edited_at ? new Date(m.edited_at) : null,
    text: opened?.value.text ?? null,
    preview: opened?.value.preview ?? null,
    forward: opened?.value.forward ?? null,
    signature: opened?.signature ?? "unsigned",
    quote: q
      ? { id: q.id, author: q.author, deleted: q.deleted, text: q.deleted ? null : await openText(ring, room, q) }
      : null,
    reactions: await chips(ring, room, meId, m.id, m.reactions),
    files: signedFiles(m.attachments ?? [], opened?.value.files),
    fileIds: opened?.value.files ?? null,
    raw: m,
  };
}

/**
 * Files to show: encrypted channels only the ids the author signed, the
 * landing channel all, none if the message could not be opened.
 */
function signedFiles(all: Attachment[], ids: number[] | null | undefined): Attachment[] {
  if (ids === undefined) return [];
  if (ids === null) return all;
  return all.filter((a) => ids.includes(a.id));
}

/** Reactions grouped by emoji, in order of first arrival; invalid signatures left out. */
async function chips(ring: Keyring, room: Room, meId: number, messageId: number, reactions: Reaction[]): Promise<Chip[]> {
  const out: Chip[] = [];
  for (const r of reactions) {
    const opened = await openReaction(ring, room, messageId, r);
    if (opened === null || opened.signature === "invalid") continue;
    const emoji = opened.emoji;
    let chip = out.find((c) => c.emoji === emoji);
    if (!chip) {
      chip = { emoji, users: [], mine: null };
      out.push(chip);
    }
    if (!chip.users.includes(r.user_id)) chip.users.push(r.user_id);
    if (r.user_id === meId && chip.mine === null) chip.mine = r.id;
  }
  return out;
}

/** Quick reactions: recently used ones, then the design's defaults. */
export function quickReactions(): string[] {
  return [...new Set([...recentEmoji(), "\u{1F44D}", "\u{1F602}", "\u{1F525}", "\u{2764}\u{FE0F}", "\u{1F3AE}"])].slice(0, 5);
}

/** One line of plain text: markup gone, mentions as @name. */
export function plain(text: string, members: Mentionable[], meId: number): string {
  return plainText(parse(text, members, meId).blocks, t("text.deleted"));
}

export function quoteText(q: Quote, members: Mentionable[], meId: number): string {
  if (q.deleted) return t("text.quoteDeleted");
  return q.text === null ? t("text.quoteLocked") : plain(q.text, members, meId);
}

function sameDay(a: Date, b: Date): boolean {
  return a.toDateString() === b.toDateString();
}

/** "Heute", "Gestern" or the full date. */
export function dayLabel(d: Date, day: Intl.DateTimeFormat): string {
  const now = new Date();
  if (sameDay(d, now)) return t("text.today");
  if (sameDay(d, new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1))) return t("text.yesterday");
  return day.format(d);
}

/** A new day starts before message i. */
export function newDay(shown: Shown[], i: number): boolean {
  const prev = shown[i - 1];
  const cur = shown[i];
  return !!cur && (!prev || !sameDay(prev.at, cur.at));
}

/** Follow-up: same author as the message before, same day, within groupMs. */
export function grouped(shown: Shown[], i: number): boolean {
  const prev = shown[i - 1];
  const cur = shown[i];
  return (
    !!prev &&
    !!cur &&
    !cur.quote &&
    !newDay(shown, i) &&
    prev.author?.id === cur.author?.id &&
    cur.at.getTime() - prev.at.getTime() < groupMs
  );
}
