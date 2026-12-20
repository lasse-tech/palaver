<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  interface Props {
    tone?: "neutral" | "brass" | "pulse" | "live" | "count";
    dot?: boolean;
    children: Snippet;
  }

  let { tone = "neutral", dot = false, children }: Props = $props();
</script>

<span class={["pv-badge", `pv-badge--${tone}`]}>
  {#if dot}<span class="pv-badge__dot" aria-hidden="true"></span>{/if}
  {@render children()}
</span>
