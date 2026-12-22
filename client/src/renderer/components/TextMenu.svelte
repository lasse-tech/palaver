<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { EditCommand } from "../../shared/bridge";
  import { t } from "../lib/i18n.svelte";
  import type { MenuItem } from "../lib/menu";
  import ContextMenu from "./ui/ContextMenu.svelte";

  // Desktop: cut, copy, paste on text and fields; menus of the app itself come first (defaultPrevented).

  type Field = HTMLInputElement | HTMLTextAreaElement;

  const textInputs = new Set(["text", "search", "url", "email", "tel", "password", "number", ""]);

  let menu = $state<{ x: number; y: number; items: MenuItem[] } | null>(null);

  function fieldOf(target: EventTarget | null): Field | HTMLElement | null {
    if (target instanceof HTMLTextAreaElement) return target.readOnly || target.disabled ? null : target;
    if (target instanceof HTMLInputElement) {
      return textInputs.has(target.type) && !target.readOnly && !target.disabled ? target : null;
    }
    if (target instanceof HTMLElement && target.isContentEditable) return target;
    return null;
  }

  function fieldSelection(el: Field | HTMLElement): boolean {
    if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
      try {
        return el.selectionStart !== el.selectionEnd;
      } catch {
        return false;
      }
    }
    return !(window.getSelection()?.isCollapsed ?? true);
  }

  /** Focus and selection back to the field, then the command there. */
  function run(el: Field | HTMLElement, command: EditCommand): void {
    const isField = el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement;
    const start = isField ? el.selectionStart : null;
    const end = isField ? el.selectionEnd : null;
    el.focus();
    if (isField && start !== null && end !== null && command !== "selectAll") el.setSelectionRange(start, end);
    void window.palaver.editCommand?.(command);
  }

  function onContextMenu(e: MouseEvent): void {
    if (e.defaultPrevented || !window.palaver.editCommand) return;
    const field = fieldOf(e.target);
    if (field) {
      const selected = fieldSelection(field);
      e.preventDefault();
      menu = {
        x: e.clientX,
        y: e.clientY,
        items: [
          { label: t("edit.cut"), disabled: !selected, onSelect: () => { run(field, "cut"); } },
          { label: t("edit.copy"), disabled: !selected, onSelect: () => { run(field, "copy"); } },
          { label: t("edit.paste"), onSelect: () => { run(field, "paste"); } },
          "separator",
          { label: t("edit.selectAll"), onSelect: () => { run(field, "selectAll"); } },
        ],
      };
      return;
    }
    const text = window.getSelection()?.toString() ?? "";
    if (!text.trim()) return;
    e.preventDefault();
    menu = {
      x: e.clientX,
      y: e.clientY,
      items: [{ label: t("edit.copy"), onSelect: () => void window.palaver.copyText(text) }],
    };
  }
</script>

<svelte:window oncontextmenu={onContextMenu} />

{#if menu}
  <ContextMenu x={menu.x} y={menu.y} label={t("edit.menu")} items={menu.items} onClose={() => (menu = null)} />
{/if}
