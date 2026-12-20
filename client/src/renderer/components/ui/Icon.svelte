<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { type IconName, icons, type Shape } from "./icons";

  interface Props {
    name: IconName;
    size?: number;
    /** Accessible label; sets role="img". */
    label?: string;
    class?: string;
  }

  let { name, size = 20, label, class: className = "" }: Props = $props();

  const shapes: Shape[] = $derived(icons[name]);
</script>

<svg
  class={["pv-icon", className]}
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="1.75"
  stroke-linecap="round"
  stroke-linejoin="round"
  role={label ? "img" : undefined}
  aria-label={label}
  aria-hidden={label ? undefined : "true"}
>
  {#each shapes as [tag, attrs], i (i)}
    <svelte:element this={tag} {...attrs} />
  {/each}
</svg>
