<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";
  import Checkbox from "./Checkbox.svelte";
  import IconButton from "./IconButton.svelte";
  import SettingRow from "./SettingRow.svelte";

  // Design system SoundRow: toggle and play button (only with onPlay).

  interface Props {
    label: string;
    hint?: string | undefined;
    checked: boolean;
    disabled?: boolean;
    onchange: (checked: boolean) => void;
    onPlay?: (() => void) | undefined;
  }

  let { label, hint, checked, disabled = false, onchange, onPlay }: Props = $props();
</script>

<SettingRow>
  <Checkbox {label} {hint} {checked} {disabled} {onchange} />
  {#snippet aside()}
    {#if onPlay}
      <IconButton icon="play" size="sm" label={t("settings.soundPreview", { event: label })} disabled={disabled} onclick={onPlay} />
    {/if}
  {/snippet}
</SettingRow>
