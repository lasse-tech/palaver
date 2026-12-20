<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";

  import { type AfkSetting, afkMinutes, type Api, type Channel } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import SettingsSection from "./ui/SettingsSection.svelte";

  interface Props {
    api: Api;
    /** Setting as reported by the server. */
    afk: AfkSetting;
  }

  let { api, afk }: Props = $props();

  let channelId = $state<number | null>(untrack(() => afk.channel_id));
  let minutes = $state(untrack(() => afk.minutes));
  let voiceChannels = $state<Channel[]>([]);
  let busy = $state(false);
  let error = $state("");
  let saved = $state(false);

  $effect(() => {
    api.channels().then(
      (all) => (voiceChannels = all.filter((c) => c.kind === "voice")),
      (err: unknown) => (error = errorText(err)),
    );
  });

  const valid = $derived(Number.isInteger(minutes) && minutes >= afkMinutes.min && minutes <= afkMinutes.max);

  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!valid) return;
    busy = true;
    error = "";
    saved = false;
    try {
      await api.setAfk({ channel_id: channelId, minutes });
      saved = true;
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<SettingsSection title={t("afk.title")}>
  <form class="afk" novalidate onsubmit={save}>
    <label class="field">
      {t("afk.channel")}
      <select
        value={channelId === null ? "" : String(channelId)}
        onchange={(e) => {
          const v = e.currentTarget.value;
          channelId = v === "" ? null : Number(v);
          saved = false;
        }}
      >
        <option value="">{t("afk.none")}</option>
        {#each voiceChannels as c (c.id)}<option value={String(c.id)}>{c.name}</option>{/each}
      </select>
    </label>
    <label class="field">
      {t("afk.minutes")}
      <input
        type="number"
        min={afkMinutes.min}
        max={afkMinutes.max}
        step="1"
        bind:value={minutes}
        oninput={() => (saved = false)}
        aria-invalid={valid ? undefined : true}
      />
      <span class="hint">{t("afk.minutesHint", { min: afkMinutes.min, max: afkMinutes.max })}</span>
    </label>
    <div class="row">
      <button type="submit" class="pv-btn pv-btn--primary pv-btn--sm" disabled={busy || !valid}>{t("afk.save")}</button>
      {#if saved}<span class="hint" role="status">{t("afk.saved")}</span>{/if}
    </div>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </form>
</SettingsSection>

<style>
  .afk {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    font: 500 var(--pv-ts-label) var(--pv-sans);
  }

  .field input {
    max-width: 120px;
  }

  .row {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }

  .error {
    color: var(--live);
  }
</style>
