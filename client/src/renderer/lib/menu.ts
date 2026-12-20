// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { IconName } from "../components/ui/icons";

/** Context menu entry (components/ui/ContextMenu.svelte). */
export interface MenuEntry {
  label: string;
  /** Second line, smaller type. */
  hint?: string;
  /** Action (entries without submenu). */
  onSelect?: () => void;
  /** Submenu beside the entry. */
  submenu?: MenuItem[];
  danger?: boolean;
  disabled?: boolean;
  /** Icon before the label. */
  icon?: IconName;
  /** Check mark for the chosen option. */
  checked?: boolean;
  /** CSS class for the label. */
  labelClass?: string;
}

/** Non-selectable text line at the end of a menu. */
export interface MenuNote {
  note: string;
}

/** Entry, "separator", or note. */
export type MenuItem = MenuEntry | MenuNote | "separator";

/** Action sheet entry (components/ui/ActionSheet.svelte). */
export interface SheetAction {
  separator?: false;
  label: string;
  /** On all entries of a sheet or none. */
  icon?: IconName;
  /** Second line, smaller type. */
  hint?: string;
  danger?: boolean;
  onSelect: () => void;
}

/** Action sheet entry or separator. */
export type SheetItem = SheetAction | { separator: true };
