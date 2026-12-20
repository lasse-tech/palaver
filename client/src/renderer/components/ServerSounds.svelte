<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { type Api, type ServerLimits, type SoundEvent, soundEvents } from "../lib/api";
  import { i18n, t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import { sounds } from "../lib/sounds.svelte";

  // Event sounds admin (docs/sounds.md): one Ogg Opus file per event.

  interface Props {
    api: Api;
    limits: ServerLimits;
  }

  let { api, limits }: Props = $props();

  let busy = $state<SoundEvent | null>(null);
  let error = $state("");
  let input = $state<HTMLInputElement>();
  /** Event the file picker is for. */
  let target: SoundEvent | null = null;

  function pick(event: SoundEvent): void {
    target = event;
    input?.click();
  }

  async function change(event: SoundEvent, action: () => Promise<unknown>): Promise<void> {
    busy = event;
    error = "";
    try {
      await action();
      await sounds.load(api);
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = null;
    }
  }

  function picked(e: Event & { currentTarget: HTMLInputElement }): void {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = "";
    const event = target;
    if (!file || !event) return;
    // Client-side checks.
    if (file.size > limits.sound_max_bytes) {
      error = t("error.sound_too_large");
      return;
    }
    void change(event, () => api.setSound(event, file));
  }

  const kb = (bytes: number): string =>
    new Intl.NumberFormat(i18n.locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(bytes / 1024);
</script>

<section>
  <p class="hint">
    {t("sounds.format", { seconds: limits.sound_max_ms / 1000, kb: Math.round(limits.sound_max_bytes / 1024) })}
  </p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <input bind:this={input} type="file" accept=".opus,audio/ogg" hidden onchange={picked} />
  <ul>
    {#each soundEvents as event (event)}
      {@const s = sounds.loaded.get(event)}
      <li>
        <span class="name">
          <span class="label">{t(`sound.${event}`)}</span>
          <span class="state">{s ? t("sounds.size", { kb: kb(s.size) }) : t("sounds.none")}</span>
        </span>
        <span class="buttons">
          {#if s}
            <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={() => { sounds.preview(event); }}>
              {t("sounds.listen")}
            </button>
            <button
              type="button"
              class="pv-btn pv-btn--ghost pv-btn--sm"
              disabled={busy !== null}
              onclick={() => void change(event, () => api.deleteSound(event))}
            >
              {t("sounds.remove")}
            </button>
          {/if}
          <button
            type="button"
            class="pv-btn pv-btn--secondary pv-btn--sm"
            disabled={busy !== null}
            onclick={() => { pick(event); }}
          >
            {s ? t("sounds.replace") : t("sounds.upload")}
          </button>
        </span>
      </li>
    {/each}
  </ul>
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  .hint,
  .error {
    margin: 0;
  }

  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    flex-wrap: wrap;
    padding: var(--space-2) 0;
    border-bottom: 1px solid var(--line);
  }

  .name {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .label {
    font: 500 var(--pv-ts-label) var(--pv-sans);
  }

  .state {
    font: 400 var(--pv-ts-mono-sm) var(--pv-mono);
    color: var(--fg-muted);
  }

  .buttons {
    display: flex;
    gap: var(--space-1);
  }
</style>
