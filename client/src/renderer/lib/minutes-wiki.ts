// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Minutes Markdown → MediaWiki text (#120), using the editor's parser; loaded on demand.

import type { SyntaxNode } from "@lezer/common";
import { GFM, parser } from "@lezer/markdown";

const markdown = parser.configure(GFM);

/** Delimiter marks, never output. */
const marks = new Set(["EmphasisMark", "CodeMark", "LinkMark", "StrikethroughMark", "HeaderMark", "QuoteMark", "ListMark", "TaskMarker", "CodeInfo", "LinkTitle", "LinkLabel"]);

const headingLevel: Record<string, number> = {
  ATXHeading1: 1,
  ATXHeading2: 2,
  ATXHeading3: 3,
  ATXHeading4: 4,
  ATXHeading5: 5,
  ATXHeading6: 6,
  SetextHeading1: 1,
  SetextHeading2: 2,
};

function escapeHtml(text: string): string {
  return text.replace(/[&<>]/g, (c) => (c === "&" ? "&amp;" : c === "<" ? "&lt;" : "&gt;"));
}

const entity = (c: string): string => `&#${String(c.charCodeAt(0))};`;

/**
 * Text as MediaWiki shows it: no templates ({{ }}), links ([ ]), signatures (~~~), magic words (__ __), bold or
 * italics ('' '''), tags, table pipes, or list and heading marks at a line's start.
 */
function escapeWiki(text: string): string {
  return text
    .replace(/[&<>[\]{}|]|''+|__+|~~~+/g, (m) => m.replace(/./g, entity))
    .replace(/^[*#:;=-]/gm, entity);
}

function children(node: SyntaxNode): SyntaxNode[] {
  const out: SyntaxNode[] = [];
  for (let c = node.firstChild; c; c = c.nextSibling) out.push(c);
  return out;
}

class Wiki {
  constructor(private readonly src: string) {}

  text(from: number, to: number): string {
    return this.src.slice(from, to);
  }

  /** Text between inline nodes, escaped; newlines become <br />. */
  gap(from: number, to: number): string {
    return escapeWiki(this.text(from, to)).replace(/[ \t]*\n[ \t]*/g, "<br />\n");
  }

  /** Inline content between from and to, without marks. */
  inline(node: SyntaxNode, from = node.from, to = node.to): string {
    let out = "";
    let at = from;
    for (const c of children(node)) {
      if (c.to <= from || c.from >= to) continue;
      out += this.gap(at, c.from);
      at = c.to;
      // Skip "> " incl. space.
      if (c.name === "QuoteMark" && this.src[at] === " ") at++;
      if (!marks.has(c.name)) out += this.span(c);
    }
    return out + this.gap(at, to);
  }

  span(node: SyntaxNode): string {
    switch (node.name) {
      case "StrongEmphasis":
        return `'''${this.inline(node)}'''`;
      case "Emphasis":
        return `''${this.inline(node)}''`;
      case "Strikethrough":
        return `<s>${this.inline(node)}</s>`;
      case "InlineCode":
        return `<code>${this.inline(node).trim()}</code>`;
      case "Link":
      case "Image":
        return this.link(node);
      case "Autolink":
        return this.text(node.from + 1, node.to - 1);
      case "Escape":
        return escapeWiki(this.text(node.from + 1, node.to));
      case "HardBreak":
        return "<br />\n";
      default:
        return node.firstChild ? this.inline(node) : escapeWiki(this.text(node.from, node.to));
    }
  }

  /** [text](url) → [url text]; no URL: text only. */
  link(node: SyntaxNode): string {
    const lm = node.getChildren("LinkMark");
    const label = this.inline(node, lm[0]?.to ?? node.from, lm[1]?.from ?? node.to);
    const url = node.getChild("URL");
    if (!url) return label;
    // Spaces and brackets would end the wiki link early.
    const href = this.text(url.from, url.to)
      .replace(/^<|>$/g, "")
      .replace(/[ [\]]/g, (c) => encodeURIComponent(c));
    return label && label !== href ? `[${href} ${label}]` : href;
  }

  /** List items with wiki prefix; nested lists extend it. */
  list(node: SyntaxNode, prefix: string): string[] {
    const own = prefix + (node.name === "OrderedList" ? "#" : "*");
    const lines: string[] = [];
    for (const item of node.getChildren("ListItem")) {
      const parts: string[] = [];
      const nested: string[] = [];
      for (const c of children(item)) {
        if (c.name === "BulletList" || c.name === "OrderedList") nested.push(...this.list(c, own));
        else if (c.name === "Task") parts.push(this.task(c));
        else if (c.name !== "ListMark") parts.push(this.block(c).replace(/\n/g, ""));
      }
      lines.push(`${own} ${parts.join("<br />")}`.trimEnd(), ...nested);
    }
    return lines;
  }

  task(node: SyntaxNode): string {
    const marker = node.getChild("TaskMarker");
    const done = marker ? /x/i.test(this.text(marker.from, marker.to)) : false;
    return `${done ? "☑" : "☐"} ${this.inline(node).trim()}`;
  }

  table(node: SyntaxNode): string {
    const rows = ['{| class="wikitable"'];
    for (const row of children(node)) {
      if (row.name !== "TableHeader" && row.name !== "TableRow") continue;
      const head = row.name === "TableHeader";
      const cells = row.getChildren("TableCell").map((c) => this.inline(c).trim());
      rows.push("|-", `${head ? "!" : "|"} ${cells.join(head ? " !! " : " || ")}`);
    }
    rows.push("|}");
    return rows.join("\n");
  }

  code(node: SyntaxNode): string {
    let body: string;
    if (node.name === "FencedCode") {
      const text = node.getChildren("CodeText");
      const first = text[0];
      const last = text.at(-1);
      body = first && last ? this.text(first.from, last.to) : "";
    } else {
      body = this.text(node.from, node.to).replace(/^( {4}|\t)/gm, "");
    }
    return `<pre>${escapeHtml(body)}</pre>`;
  }

  block(node: SyntaxNode): string {
    const level = headingLevel[node.name];
    if (level !== undefined) {
      const eq = "=".repeat(level);
      return `${eq} ${this.inline(node).replace(/<br \/>\n/g, " ").trim()} ${eq}`;
    }
    switch (node.name) {
      case "Paragraph":
        return this.inline(node).trim();
      case "BulletList":
      case "OrderedList":
        return this.list(node, "").join("\n");
      case "Blockquote":
        return `<blockquote>\n${this.blocks(node)}\n</blockquote>`;
      case "FencedCode":
      case "CodeBlock":
        return this.code(node);
      case "Table":
        return this.table(node);
      case "HorizontalRule":
        return "----";
      case "HTMLBlock":
        return escapeWiki(this.text(node.from, node.to));
      default:
        return "";
    }
  }

  blocks(node: SyntaxNode): string {
    return children(node)
      .map((c) => this.block(c))
      .filter((b) => b !== "")
      .join("\n\n");
  }
}

/** The minutes' Markdown as MediaWiki text. */
export function toWiki(src: string): string {
  const tree = markdown.parse(src);
  return `${new Wiki(src).blocks(tree.topNode)}\n`;
}
