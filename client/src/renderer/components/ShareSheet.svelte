<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import type { ScreenShare } from "../lib/screen-share.svelte";
  import BottomSheet from "./ui/BottomSheet.svelte";
  import Icon from "./ui/Icon.svelte";

  // Android's share sheet (#55): quality before the system's consent dialog.

  interface Props {
    share: ScreenShare;
    /** The voice channel's name. */
    channel: string;
  }

  let { share, channel }: Props = $props();

  /** A phone sends 720p or 1080p, at 15 or 30 fps. */
  const resolutions = ["720p", "1080p"] as const;
  const fpsChoices = [15, 30] as const;
</script>

<BottomSheet title={t("voice.share")} onClose={() => (share.sheet = false)}>
  <div class="share-sheet">
    <p>{t("share.androidLead", { channel })}</p>
    <p class="hint">{t("share.androidHint")}</p>
    <label class="field">
      {t("share.resolution")}
      <select bind:value={share.phoneResolution}>
        {#each resolutions as r (r)}
          <option value={r}>{t(`share.resolution.${r}`)}</option>
        {/each}
      </select>
    </label>
    <label class="field">
      {t("share.fps")}
      <select bind:value={share.phoneFps}>
        {#each fpsChoices as f (f)}
          <option value={f}>{t(`share.fps.${String(f) as "15" | "30"}`)}</option>
        {/each}
      </select>
    </label>
    <div class="share-buttons">
      <button type="button" class="pv-btn pv-btn--primary" onclick={() => void share.startOnAndroid()}>
        <Icon name="screen-share" size={18} />
        {t("share.continue")}
      </button>
      <button type="button" class="pv-btn pv-btn--ghost" onclick={() => (share.sheet = false)}>{t("common.cancel")}</button>
    </div>
  </div>
</BottomSheet>

<style>
  .share-sheet {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    padding: 0 var(--space-3) var(--space-1);
  }

  .share-sheet p {
    margin: 0;
  }

  .share-buttons {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
</style>
