<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { MenuEntry, MenuItem, SheetItem } from "../../lib/menu";
  import ActionSheet from "./ActionSheet.svelte";

  // Context menu items (lib/menu.ts) as an action sheet for touch screens.
  // Submenus as a second sheet; disabled entries omitted; destructive ones last.

  interface Props {
    label: string;
    items: MenuItem[];
    onClose: () => void;
  }

  let { label, items, onClose }: Props = $props();

  /** The submenu shown instead of the menu itself; null: the menu. */
  let submenu = $state<{ label: string; items: MenuItem[] } | null>(null);
  /** Set when an entry opened its submenu. */
  let navigated = false;

  const level = $derived(submenu ?? { label, items });

  const separator: SheetItem = { separator: true };

  /** Drops leading, trailing and doubled separators. */
  function tidy(list: SheetItem[]): SheetItem[] {
    return list.filter((item, i) => !item.separator || (i > 0 && i < list.length - 1 && !list[i + 1]?.separator));
  }

  /** Plain entries, then destructive ones after a separator. */
  function sheetItems(items: MenuItem[]): SheetItem[] {
    const plain: SheetItem[] = [];
    const destructive: SheetItem[] = [];
    for (const item of items) {
      if (item === "separator") plain.push(separator);
      else if (!("note" in item) && !item.disabled) (item.danger ? destructive : plain).push(sheetAction(item));
    }
    const out = tidy(plain);
    if (destructive.length === 0) return out;
    return out.length > 0 ? [...out, separator, ...destructive] : destructive;
  }

  const entries = $derived(sheetItems(level.items));

  const note = $derived(level.items.find((item) => item !== "separator" && "note" in item)?.note);

  function sheetAction(entry: MenuEntry): SheetItem {
    const sub = entry.submenu;
    return {
      label: entry.label,
      ...(entry.hint === undefined ? {} : { hint: entry.hint }),
      ...(entry.danger === undefined ? {} : { danger: entry.danger }),
      onSelect: sub
        ? () => {
            navigated = true;
            submenu = { label: entry.label, items: sub };
          }
        : (entry.onSelect ?? (() => undefined)),
    };
  }

  // Closes the menu unless a submenu was opened.
  function closed(): void {
    queueMicrotask(() => {
      if (!navigated) onClose();
      navigated = false;
    });
  }
</script>

{#key level}
  <ActionSheet label={level.label} items={entries} {note} onClose={closed} />
{/key}
