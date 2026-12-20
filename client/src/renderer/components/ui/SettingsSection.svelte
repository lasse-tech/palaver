<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  import Badge from "./Badge.svelte";

  // Settings group with optional condition badge.

  interface Props {
    title: string;
    badge?: string | undefined;
    description?: string | undefined;
    children: Snippet;
  }

  let { title, badge, description, children }: Props = $props();

  const id = `setsec-${Math.random().toString(36).slice(2)}`;
</script>

<section class="pv-setsec" aria-labelledby={id}>
  <div class="pv-setsec__head">
    <h4 class="pv-setsec__title" {id}>{title}</h4>
    {#if badge}<Badge>{badge}</Badge>{/if}
  </div>
  {#if description}<p class="pv-setsec__desc">{description}</p>{/if}
  <div class="pv-setsec__body">{@render children()}</div>
</section>
