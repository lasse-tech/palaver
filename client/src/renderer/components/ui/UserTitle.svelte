<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  // Title next to a name (given by an admin or a role's name).

  interface Props {
    title: string;
  }

  let { title }: Props = $props();
</script>

<span class="pv-title" {title}>{title}</span>
