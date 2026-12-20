<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Presence } from "../../lib/api";

  // Design-system PresenceDot: the presence badge on its own (the lead of a status row).

  let { presence }: { presence: Presence } = $props();
</script>

<span class="pv-presencedot"
  ><span class={["pv-presence", `pv-presence--${presence === "invisible" ? "offline" : presence}`]}></span></span
>
