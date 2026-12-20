<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { MenuItem } from "../lib/menu";
  import { pointer } from "../lib/pointer.svelte";
  import ContextMenu from "./ui/ContextMenu.svelte";
  import MenuSheet from "./ui/MenuSheet.svelte";

  // Touch: the design system's action sheet; otherwise a context menu at (x, y).

  interface Props {
    x: number;
    y: number;
    label: string;
    items: MenuItem[];
    onClose: () => void;
  }

  let { x, y, label, items, onClose }: Props = $props();
</script>

{#if pointer.touch}
  <MenuSheet {label} {items} {onClose} />
{:else}
  <ContextMenu {x} {y} {label} {items} {onClose} />
{/if}
