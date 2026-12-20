<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons";

  // Info or warning notice; warnings are alerts.

  interface Props {
    tone?: "info" | "warning";
    icon?: IconName | undefined;
    children: Snippet;
  }

  let { tone = "info", icon, children }: Props = $props();
</script>

<div class={["pv-notice", `pv-notice--${tone}`]} role={tone === "warning" ? "alert" : "status"}>
  {#if icon}<Icon name={icon} size={16} />{/if}
  <span class="pv-notice__text">{@render children()}</span>
</div>
