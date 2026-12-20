// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Minutes formats and shortcuts (design-system FormatCommand, FormatState, FMT_KEYS); no CodeMirror import.

export type FormatCommand = "p" | "h1" | "h2" | "h3" | "bold" | "italic" | "code" | "link" | "li" | "ol" | "task" | "quote";
export type BlockFormat = "p" | "h1" | "h2" | "h3" | "li" | "ol" | "task" | "quote";

/** Formats at the cursor. */
export interface FormatState {
  block: BlockFormat;
  bold: boolean;
  italic: boolean;
  code: boolean;
  link: boolean;
}

/** Shortcuts as CodeMirror key names ("Mod": Cmd/Ctrl). */
export const formatKeys: Partial<Record<FormatCommand, string>> = {
  p: "Mod-Shift-0",
  h1: "Mod-Shift-1",
  h2: "Mod-Shift-2",
  h3: "Mod-Shift-3",
  bold: "Mod-b",
  italic: "Mod-i",
  code: "Mod-e",
  link: "Mod-k",
  li: "Mod-Shift-8",
  ol: "Mod-Shift-7",
  task: "Mod-Shift-9",
};
