<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Presence } from "../../lib/api";
  import { t } from "../../lib/i18n.svelte";

  interface Props {
    name: string;
    /** Picture URL; absent: initials. */
    src?: string | undefined;
    size?: "sm" | "md" | "lg" | "xl";
    speaking?: boolean;
    /** Status badge (dot, crescent, bar, ring). */
    presence?: Presence | undefined;
  }

  let { name, src, size = "md", speaking = false, presence }: Props = $props();

  const px = { sm: 24, md: 40, lg: 72, xl: 88 } as const;

  // First letter or digit of the first two words ("Lars / Rosalita" → "LR").
  const initials = $derived(
    name
      .split(/\s+/)
      .map((w) => /[\p{L}\p{N}]/u.exec(w)?.[0] ?? "")
      .filter(Boolean)
      .slice(0, 2)
      .join("")
      .toUpperCase() || "?",
  );
</script>

<span
  class={["pv-avatar", `pv-avatar--${size}`, speaking && "pv-avatar--speaking"]}
  style:width="{px[size]}px"
  style:height="{px[size]}px"
>
  <span class="pv-avatar__face" style:font-size="{Math.round(px[size] * 0.4)}px" aria-hidden="true">
    {#if src}<img {src} alt="" />{:else}{initials}{/if}
  </span>
  {#if presence}
    <!-- Invisible shown as offline. -->
    <span
      class={["pv-presence", `pv-presence--${presence === "invisible" ? "offline" : presence}`]}
      role="img"
      aria-label={t(`status.${presence}`)}
    ></span>
  {/if}
</span>
