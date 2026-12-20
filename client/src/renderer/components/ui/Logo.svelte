<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  interface Props {
    size?: number;
  }

  let { size = 28 }: Props = $props();
</script>

<!-- Palaver mark (resources/palaver-mark.svg), fixed brand colours. -->
<svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true">
  <path
    d="M18 6h28a14 14 0 0 1 14 14v14a14 14 0 0 1-14 14H28l-12 10v-10.4A14 14 0 0 1 4 34V20A14 14 0 0 1 18 6z"
    fill="#f2b23a"
  />
  <rect x="20.5" y="20" width="6" height="14" rx="3" fill="#232830" />
  <rect x="29" y="15" width="6" height="24" rx="3" fill="#232830" />
  <rect x="37.5" y="22" width="6" height="10" rx="3" fill="#232830" />
</svg>
