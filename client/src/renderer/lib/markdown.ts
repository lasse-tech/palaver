// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Markdown of messages and documents as a block tree for MarkdownBlocks.svelte;
// no HTML, no images, links only http(s) and mailto.

import { lexer, Marked, type MarkedToken, type Token, type Tokens } from "marked";

export type Inline =
  | { k: "text"; text: string }
  | { k: "strong" | "em" | "del"; children: Inline[] }
  | { k: "code"; text: string }
  | { k: "br" }
  /** name "": the account is gone. */
  | { k: "mention"; userId: number; name: string; me: boolean }
  /** href null: not a link that may be opened; the text shows plain. */
  | { k: "link"; href: string | null; children: Inline[] };

export interface ListItem {
  /** null: no task list item; else whether it is ticked. */
  task: boolean | null;
  children: Block[];
}

export type Block =
  | { k: "heading"; level: number; children: Inline[] }
  | { k: "para"; children: Inline[] }
  /** Text of a tight list item: a paragraph without spacing. */
  | { k: "plain"; children: Inline[] }
  | { k: "code"; text: string }
  | { k: "quote"; children: Block[] }
  | { k: "list"; ordered: boolean; start: number; items: ListItem[] }
  | { k: "hr" }
  | { k: "table"; align: ("left" | "center" | "right" | null)[]; head: Inline[][]; rows: Inline[][][] };

/** A link target that may be opened, or null. */
function safeHref(href: string): string | null {
  return /^(https?:|mailto:)/i.test(href.trim()) ? href.trim() : null;
}

/** A mention, as the message tokenizer below emits it. */
interface MentionToken extends Tokens.Generic {
  type: "mention";
  raw: string;
  userId: number;
  name: string;
  me: boolean;
}

function isMention(t: Token): t is MentionToken {
  return t.type === "mention";
}

function inline(tokens: Token[] | undefined): Inline[] {
  const out: Inline[] = [];
  for (const g of tokens ?? []) {
    if (isMention(g)) {
      out.push({ k: "mention", userId: g.userId, name: g.name, me: g.me });
      continue;
    }
    // Generic tokens: mentions and plain text only.
    const t = g as MarkedToken;
    switch (t.type) {
      case "strong":
      case "em":
      case "del":
        out.push({ k: t.type, children: inline(t.tokens) });
        break;
      case "codespan":
        out.push({ k: "code", text: t.text });
        break;
      case "br":
        out.push({ k: "br" });
        break;
      case "link":
        out.push({ k: "link", href: safeHref(t.href), children: inline(t.tokens) });
        break;
      case "image":
        // Not loaded: the alt text, linking to the image.
        out.push({ k: "link", href: safeHref(t.href), children: [{ k: "text", text: t.text || t.href }] });
        break;
      case "text":
        out.push(...(t.tokens ? inline(t.tokens) : [{ k: "text" as const, text: t.text }]));
        break;
      case "escape":
        out.push({ k: "text", text: t.text });
        break;
      case "html":
        out.push({ k: "text", text: t.raw });
        break;
      default:
        if ("raw" in t && t.type !== "checkbox") out.push({ k: "text", text: t.raw });
    }
  }
  return out;
}

function align(a: Tokens.Table["align"][number]): "left" | "center" | "right" | null {
  return a ?? null;
}

/** chat: HTML blocks as text; a lone "#" or "-" stays text. */
function blocks(tokens: Token[] | undefined, chat: boolean): Block[] {
  const out: Block[] = [];
  // Generic tokens: none are block level.
  for (const t of (tokens ?? []) as MarkedToken[]) {
    const empty =
      (t.type === "heading" && t.text.trim() === "") || (t.type === "list" && t.items.every((i) => i.text.trim() === ""));
    if (chat && empty) {
      out.push({ k: "para", children: [{ k: "text", text: t.raw.trim() }] });
      continue;
    }
    switch (t.type) {
      case "space":
      case "def":
      case "checkbox":
        break;
      case "heading":
        out.push({ k: "heading", level: Math.min(Math.max(t.depth, 1), 6), children: inline(t.tokens) });
        break;
      case "paragraph":
        out.push({ k: "para", children: inline(t.tokens) });
        break;
      case "text":
        out.push({ k: "plain", children: t.tokens ? inline(t.tokens) : [{ k: "text", text: t.text }] });
        break;
      case "code":
        out.push({ k: "code", text: t.text });
        break;
      case "blockquote":
        out.push({ k: "quote", children: blocks(t.tokens, chat) });
        break;
      case "list":
        out.push({
          k: "list",
          ordered: t.ordered,
          start: typeof t.start === "number" ? t.start : 1,
          items: t.items.map((item) => ({ task: item.task ? !!item.checked : null, children: blocks(item.tokens, chat) })),
        });
        break;
      case "hr":
        out.push({ k: "hr" });
        break;
      case "table":
        out.push({
          k: "table",
          align: t.align.map(align),
          head: t.header.map((c) => inline(c.tokens)),
          rows: t.rows.map((r) => r.map((c) => inline(c.tokens))),
        });
        break;
      case "html":
        out.push(chat ? { k: "para", children: [{ k: "text", text: t.text.replace(/\n+$/, "") }] } : { k: "code", text: t.text });
        break;
      default:
        if ("raw" in t) out.push({ k: "plain", children: [{ k: "text", text: t.raw }] });
    }
  }
  return out;
}

/** Parses a Markdown document (GitHub flavour) into blocks. */
export function parseMarkdown(text: string): Block[] {
  return blocks(lexer(text, { gfm: true }), false);
}

// Messages ------------------------------------------------------------------

/** Someone who can be mentioned. */
interface Member {
  id: number;
  display_name: string;
}

/** What the message tokenizers need while one message is lexed (lexing is synchronous). */
let current: {
  members: readonly Member[];
  /** Display names, longest first, so "Lars / Rosalita" wins over "Lars". */
  names: Member[];
  meId: number;
  mentionsMe: boolean;
} = { members: [], names: [], meId: 0, mentionsMe: false };

const TOKEN = /^<@(\d{1,18})>/;
const WORD = /[\p{L}\p{N}]$/u;

/** A literal piece of text that marked should leave alone. */
const literal = (raw: string): Tokens.Text => ({ type: "text", raw, text: raw });

/** Chat flavour: GitHub Markdown, newline as line break, chat text kept as typed. */
const chat = new Marked({ gfm: true, breaks: true });
chat.use({
  extensions: [
    {
      // <@id>, or "@Display Name" in older messages.
      name: "mention",
      level: "inline",
      start: (src) => {
        const i = src.indexOf("@");
        if (i < 0) return undefined;
        return i > 0 && src.charAt(i - 1) === "<" ? i - 1 : i;
      },
      tokenizer(src, tokens): MentionToken | undefined {
        const token = TOKEN.exec(src);
        if (token) {
          const id = Number(token[1]);
          const me = id === current.meId;
          if (me) current.mentionsMe = true;
          const name = current.members.find((m) => m.id === id)?.display_name ?? "";
          return { type: "mention", raw: token[0], userId: id, name, me };
        }
        if (!src.startsWith("@")) return undefined;
        // Not glued to a word before it ("mail@Lars").
        const before = tokens.at(-1);
        if (before && WORD.test(before.raw)) return undefined;
        const lower = src.slice(1).toLowerCase();
        const hit = current.names.find((m) => {
          const name = m.display_name.toLowerCase();
          if (!lower.startsWith(name)) return false;
          const after = lower.charAt(name.length);
          return after === "" || !/[\p{L}\p{N}_]/u.test(after);
        });
        if (!hit) return undefined;
        const me = hit.id === current.meId;
        if (me) current.mentionsMe = true;
        return { type: "mention", raw: src.slice(0, 1 + hit.display_name.length), userId: hit.id, name: hit.display_name, me };
      },
    },
    {
      // "2*3*4": single asterisk after a letter or digit is text.
      name: "midword-star",
      level: "inline",
      tokenizer(src, tokens) {
        if (!/^\*(?!\*)/.test(src)) return undefined;
        const before = tokens.at(-1);
        return before && WORD.test(before.raw) ? literal("*") : undefined;
      },
    },
    {
      // "~5 min": single tilde is text.
      name: "single-tilde",
      level: "inline",
      tokenizer: (src) => (/^~(?!~)/.test(src) ? literal("~") : undefined),
    },
    {
      // The shrug keeps its arm.
      name: "shrug",
      level: "inline",
      start: (src) => {
        const i = src.indexOf("¯\\_(");
        return i < 0 ? undefined : i;
      },
      tokenizer: (src) => (src.startsWith("¯\\_(ツ)_/¯") ? literal("¯\\_(ツ)_/¯") : undefined),
    },
  ],
  tokenizer: {
    // No indented code.
    code: () => undefined,
    // No setext headings.
    lheading: () => undefined,
    // No link definitions.
    def: () => undefined,
    // Quotes need "> ".
    blockquote: (src) => (/^ {0,3}>(?:[ \t>]|\n|$)/.test(src) ? false : undefined),
  },
});

export interface ParsedMessage {
  blocks: Block[];
  /** Whether the text mentions the given user. */
  mentionsMe: boolean;
}

/** Parses a chat message: Markdown in the chat flavour, with mentions. */
export function parseMessage(text: string, members: readonly Member[], meId: number): ParsedMessage {
  current = {
    members,
    names: members.filter((m) => m.display_name.length > 0).sort((a, b) => b.display_name.length - a.display_name.length),
    meId,
    mentionsMe: false,
  };
  try {
    const out = blocks(chat.lexer(text), true);
    return { blocks: out, mentionsMe: current.mentionsMe };
  } finally {
    current = { members: [], names: [], meId: 0, mentionsMe: false };
  }
}

function inlineText(nodes: Inline[], gone: string): string {
  return nodes
    .map((n) => {
      switch (n.k) {
        case "text":
        case "code":
          return n.text;
        case "br":
          return " ";
        case "mention":
          return `@${n.name === "" ? gone : n.name}`;
        default:
          return inlineText(n.children, gone);
      }
    })
    .join("");
}

/** One line of plain text (for quotes): markup gone, mentions as @name, gone for deleted accounts. */
export function plainText(list: Block[], gone: string): string {
  return list
    .map((b) => {
      switch (b.k) {
        case "heading":
        case "para":
        case "plain":
          return inlineText(b.children, gone);
        case "code":
          return b.text.replace(/\s+/g, " ");
        case "quote":
          return plainText(b.children, gone);
        case "list":
          return b.items.map((i) => plainText(i.children, gone)).join(" ");
        case "hr":
          return "";
        case "table":
          return [b.head, ...b.rows].map((r) => r.map((c) => inlineText(c, gone)).join(" ")).join(" ");
      }
    })
    .filter((s) => s !== "")
    .join(" ");
}

/** The first link target in the blocks that passes accept (links in code do not count). */
export function firstHref(list: Block[], accept: (href: string) => boolean): string | null {
  const inl = (nodes: Inline[]): string | null => {
    for (const n of nodes) {
      if (n.k === "link" && n.href !== null && accept(n.href)) return n.href;
      if ("children" in n) {
        const h = inl(n.children);
        if (h !== null) return h;
      }
    }
    return null;
  };
  const rows = (cells: Inline[][][]): string | null => {
    for (const r of cells) {
      for (const c of r) {
        const h = inl(c);
        if (h !== null) return h;
      }
    }
    return null;
  };
  for (const b of list) {
    let h: string | null = null;
    switch (b.k) {
      case "heading":
      case "para":
      case "plain":
        h = inl(b.children);
        break;
      case "quote":
        h = firstHref(b.children, accept);
        break;
      case "list":
        h = firstHref(
          b.items.flatMap((i) => i.children),
          accept,
        );
        break;
      case "table":
        h = rows([b.head, ...b.rows]);
        break;
      default:
    }
    if (h !== null) return h;
  }
  return null;
}
