// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Minutes formatting commands (#120): inline marks, line prefixes, links.

import { syntaxTree } from "@codemirror/language";
import { EditorSelection, type EditorState, type StateCommand } from "@codemirror/state";
import type { SyntaxNode } from "@lezer/common";

import type { BlockFormat, FormatCommand, FormatState } from "./minutes-keys";

type InlineFormat = "bold" | "italic" | "code";

const inline: Record<InlineFormat, { mark: string; node: string }> = {
  bold: { mark: "**", node: "StrongEmphasis" },
  italic: { mark: "*", node: "Emphasis" },
  code: { mark: "`", node: "InlineCode" },
};

/** Heading, list, task or quote prefix after indentation. */
const prefixPattern = /^(\s*)(#{1,6} |[-*+] \[[ xX]\] |[-*+] |\d+[.)] |> )?/;

function prefixFor(format: BlockFormat, index: number): string {
  switch (format) {
    case "p":
      return "";
    case "h1":
      return "# ";
    case "h2":
      return "## ";
    case "h3":
      return "### ";
    case "li":
      return "- ";
    case "ol":
      return `${String(index + 1)}. `;
    case "task":
      return "- [ ] ";
    case "quote":
      return "> ";
  }
}

/** Block format of a line prefix. */
function blockOf(prefix: string): BlockFormat {
  if (/^#{4,6} $/.test(prefix) || prefix === "### ") return "h3";
  if (prefix === "## ") return "h2";
  if (prefix === "# ") return "h1";
  if (/^[-*+] \[[ xX]\] $/.test(prefix)) return "task";
  if (/^[-*+] $/.test(prefix)) return "li";
  if (/^\d+[.)] $/.test(prefix)) return "ol";
  if (prefix === "> ") return "quote";
  return "p";
}

/** Innermost node of the given name around pos. */
function around(state: EditorState, pos: number, name: string): SyntaxNode | null {
  for (let node: SyntaxNode | null = syntaxTree(state).resolveInner(pos, -1); node; node = node.parent) {
    if (node.name === name) return node;
  }
  return null;
}

/** Formats active at the main selection's head. */
export function formatState(state: EditorState): FormatState {
  const head = state.selection.main.head;
  const line = state.doc.lineAt(head);
  return {
    block: blockOf(prefixPattern.exec(line.text)?.[2] ?? ""),
    bold: around(state, head, "StrongEmphasis") !== null,
    italic: around(state, head, "Emphasis") !== null,
    code: around(state, head, "InlineCode") !== null,
    link: around(state, head, "Link") !== null,
  };
}

/** Toggles an inline format on every selection range. */
function toggleInline(format: InlineFormat): StateCommand {
  const { mark, node } = inline[format];
  const n = mark.length;
  return ({ state, dispatch }) => {
    const tr = state.changeByRange((range) => {
      let { from, to } = range;
      // Already formatted: unwrap.
      for (let at: SyntaxNode | null = syntaxTree(state).resolveInner(from, 1); at; at = at.parent) {
        if (at.name === node && at.from <= from && at.to >= to) {
          return {
            changes: [
              { from: at.from, to: at.from + n },
              { from: at.to - n, to: at.to },
            ],
            range: EditorSelection.range(Math.max(at.from, range.anchor - n), Math.max(at.from, range.head - n)),
          };
        }
      }
      if (from === to) {
        // No selection: word at the cursor.
        const word = state.wordAt(from);
        if (!word) return { range };
        ({ from, to } = word);
      }
      // Trim edge spaces out of the marks.
      const text = state.sliceDoc(from, to);
      from += text.length - text.trimStart().length;
      to -= text.length - text.trimEnd().length;
      if (from >= to) return { range };
      return {
        changes: [
          { from, insert: mark },
          { from: to, insert: mark },
        ],
        range: EditorSelection.range(from + n, to + n),
      };
    });
    dispatch(state.update(tr, { scrollIntoView: true, userEvent: "input.format" }));
    return true;
  };
}

/** Sets a block format on selected lines; lists, tasks, quotes toggle; "p" clears. */
function setBlock(format: BlockFormat): StateCommand {
  return ({ state, dispatch }) => {
    const changes: { from: number; to: number; insert: string }[] = [];
    const seen = new Set<number>();
    for (const range of state.selection.ranges) {
      const first = state.doc.lineAt(range.from).number;
      const last = state.doc.lineAt(range.to).number;
      const lines = [];
      for (let i = first; i <= last; i++) {
        if (!seen.has(i)) lines.push(state.doc.line(i));
        seen.add(i);
      }
      const toggles = format === "li" || format === "ol" || format === "task" || format === "quote";
      const all = toggles && lines.every((l) => blockOf(prefixPattern.exec(l.text)?.[2] ?? "") === format);
      lines.forEach((l, i) => {
        const m = prefixPattern.exec(l.text);
        const indent = m?.[1] ?? "";
        const old = m?.[2] ?? "";
        changes.push({ from: l.from + indent.length, to: l.from + indent.length + old.length, insert: all ? "" : prefixFor(format, i) });
      });
    }
    dispatch(state.update({ changes, scrollIntoView: true, userEvent: "input.format" }));
    return true;
  };
}

/** Toolbar or shortcut command; "link" is a no-op here. */
export function formatCommand(cmd: FormatCommand): StateCommand {
  if (cmd === "bold" || cmd === "italic" || cmd === "code") return toggleInline(cmd);
  if (cmd === "link") return () => false;
  return setBlock(cmd);
}

/** Link at the cursor or link editor seed. */
export interface LinkAt {
  /** Link range, if the cursor is in one. */
  from: number;
  to: number;
  href: string;
  text: string;
  existing: boolean;
  /** No selection and no link: text field needed. */
  needsText: boolean;
}

/** Link at the cursor, or the selection to wrap. */
export function linkAt(state: EditorState): LinkAt {
  const { from, to, head } = state.selection.main;
  const node = around(state, head, "Link");
  if (node) {
    const url = node.getChild("URL");
    const marks = node.getChildren("LinkMark");
    const textFrom = marks[0]?.to ?? node.from;
    const textTo = marks[1]?.from ?? node.to;
    return {
      from: node.from,
      to: node.to,
      href: url ? state.sliceDoc(url.from, url.to) : "",
      text: state.sliceDoc(textFrom, textTo),
      existing: true,
      needsText: false,
    };
  }
  return { from, to, href: "", text: state.sliceDoc(from, to), existing: false, needsText: from === to };
}

/** Markdown link text: brackets escaped. */
function linkText(text: string): string {
  return text.replace(/[[\]\\]/g, (c) => `\\${c}`);
}

/** Markdown link target: spaces and parentheses escaped. */
function linkTarget(href: string): string {
  return href.trim().replace(/[()\s]/g, (c) => encodeURIComponent(c));
}

/** Writes a link: replaces at `at`, wraps the selection, or inserts `text`. */
export function applyLink(at: LinkAt, href: string, text: string): StateCommand {
  return ({ state, dispatch }) => {
    const label = at.existing || !at.needsText ? at.text : text.trim() || href.trim();
    const insert = `[${at.existing ? label : linkText(label)}](${linkTarget(href)})`;
    dispatch(
      state.update({
        changes: { from: at.from, to: at.to, insert },
        selection: { anchor: at.from + insert.length },
        scrollIntoView: true,
        userEvent: "input.format",
      }),
    );
    return true;
  };
}

/** Removes the link at `at`, keeps its text. */
export function removeLink(at: LinkAt): StateCommand {
  return ({ state, dispatch }) => {
    dispatch(
      state.update({
        changes: { from: at.from, to: at.to, insert: at.text },
        selection: { anchor: at.from + at.text.length },
        userEvent: "input.format",
      }),
    );
    return true;
  };
}
