<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script module lang="ts">
  /** Initials for a server without a picture: the first letters of up to two words, upper case. */
  export function serverInitials(name: string): string {
    return name
      .trim()
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((w) => w[0]?.toLocaleUpperCase() ?? "")
      .join("");
  }
</script>

<script lang="ts">
  import Logo from "./Logo.svelte";

  interface Props {
    /** Picture URL; absent: initials of `name`, else the Palaver mark. */
    src?: string | undefined;
    /** Height in pixels; max width 3×. */
    size?: number;
    /** Server name for the initials tile (server rail, #135). */
    name?: string | undefined;
    /** The shown server: initials in brass. */
    active?: boolean;
  }

  let { src, size = 32, name, active = false }: Props = $props();
</script>

<!-- Server picture as is: no tile, no rounding. -->
{#if src}
  <img class="pv-serverpic" {src} alt="" style:height="{size}px" style:max-width="{size * 3}px" />
{:else if name}
  <span
    class={["pv-serverpic-ini", active && "pv-serverpic-ini--active"]}
    aria-hidden="true"
    style:width="{size}px"
    style:height="{size}px">{serverInitials(name)}</span
  >
{:else}
  <Logo {size} />
{/if}
