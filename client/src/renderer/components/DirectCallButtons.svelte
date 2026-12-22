<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import IconButton from "./ui/IconButton.svelte";

  // 1:1 call buttons of a direct message: channel header, phone top bar.

  interface Props {
    video: boolean;
    onCall: (video: boolean) => void;
  }

  let { video, onCall }: Props = $props();
</script>

<IconButton
  icon="phone"
  size="sm"
  label={t("call.voice")}
  onclick={() => {
    onCall(false);
  }}
/>
{#if video}
  <IconButton
    icon="video"
    size="sm"
    label={t("call.video")}
    onclick={() => {
      onCall(true);
    }}
  />
{/if}
