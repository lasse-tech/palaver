// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Bridge between the minutes editor (components/ui/MarkdownDoc) and FormatToolbar.
// No CodeMirror import.

import type { FormatCommand, FormatState } from "./minutes-keys";

/** The link editor's state (the design system's LinkEditState). */
export interface LinkEditState {
  open: boolean;
  href: string;
  text: string;
  /** No selection: ask for the text too. */
  needsText: boolean;
  /** The cursor is in a link: offer remove and open. */
  existing: boolean;
}

/** What the editor does for the toolbar. */
export interface EditorOps {
  run: (cmd: FormatCommand) => void;
  /** The link at the cursor, or a new one around the selection. */
  link: () => Omit<LinkEditState, "open">;
  applyLink: (href: string, text: string) => void;
  removeLink: () => void;
  insert: (text: string) => void;
  focus: () => void;
}

const nothing: FormatState = { block: "p", bold: false, italic: false, code: false, link: false };

export class MinutesEditorControl {
  /** Formats at the cursor. */
  state = $state<FormatState>(nothing);
  /** An editor is attached. */
  ready = $state(false);
  /** The link editor, while open. */
  link = $state<LinkEditState | null>(null);

  #ops: EditorOps | null = null;

  attach(ops: EditorOps, state: FormatState): void {
    this.#ops = ops;
    this.ready = true;
    this.state = state;
  }

  detach(ops: EditorOps): void {
    if (this.#ops !== ops) return;
    this.#ops = null;
    this.ready = false;
    this.link = null;
  }

  update(state: FormatState): void {
    this.state = state;
  }

  /** Runs a toolbar command; "link" opens the link editor. */
  run(cmd: FormatCommand): void {
    if (cmd === "link") this.openLink();
    else this.#ops?.run(cmd);
  }

  openLink(): void {
    const ops = this.#ops;
    if (ops) this.link = { open: true, ...ops.link() };
  }

  applyLink(href: string, text: string): void {
    this.#ops?.applyLink(href, text);
    this.link = null;
  }

  removeLink(): void {
    this.#ops?.removeLink();
    this.link = null;
  }

  /** Closes the link editor and refocuses the document. */
  closeLink(): void {
    this.link = null;
    this.focus();
  }

  /** Focuses the document. */
  focus(): void {
    this.#ops?.focus();
  }

  /** Inserts text at the cursor. */
  insert(text: string): void {
    this.#ops?.insert(text);
  }
}
