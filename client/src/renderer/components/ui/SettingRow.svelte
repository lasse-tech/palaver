<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  // Design-system SettingRow: setting plus one trailing control.

  interface Props {
    aside?: Snippet | undefined;
    children: Snippet;
  }

  let { aside, children }: Props = $props();
</script>

<div class="pv-setrow">
  <div class="pv-setrow__main">{@render children()}</div>
  {#if aside}<div class="pv-setrow__aside">{@render aside()}</div>{/if}
</div>
