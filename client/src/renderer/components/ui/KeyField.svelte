<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";

  // The design system's KeyField: keycap plus set/change button; caller records the key.

  interface Props {
    /** The key's label; null: none bound. */
    value: string | null;
    recording: boolean;
    onRecord: () => void;
  }

  let { value, recording, onRecord }: Props = $props();
</script>

<div class="pv-keyfield">
  <kbd class={["pv-keycap", recording && "pv-keycap--rec", !recording && value === null && "pv-keycap--empty"]}>
    {recording ? t("settings.pttWaiting") : (value ?? t("settings.pttNone"))}
  </kbd>
  {#if !recording}
    <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" onclick={onRecord}>
      {value === null ? t("settings.pttSet") : t("settings.pttChange")}
    </button>
  {/if}
</div>
