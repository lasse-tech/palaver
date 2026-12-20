<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import {
    type AppAudioSource,
    type ScreenSource,
    type ShareFps,
    shareFpsChoices,
    type ShareResolution,
    shareResolutions,
  } from "../../shared/bridge";
  import { t } from "../lib/i18n.svelte";
  import type { AudioChoice } from "../lib/share";
  import { settings } from "../lib/settings.svelte";
  import Modal from "./Modal.svelte";
  import Badge from "./ui/Badge.svelte";

  interface Props {
    /** null: still loading. */
    sources: ScreenSource[] | null;
    /** Sound may go with the share: needs Speak in the call. */
    audioAllowed: boolean;
    onPick: (id: string, audio: AudioChoice) => void;
    onCancel: () => void;
  }

  let { sources, audioAllowed, onPick, onCancel }: Props = $props();

  const canAudio = $derived(audioAllowed && window.palaver.canShareAudio === true);

  // Linux with PipeWire: one program's audio.
  let appAudio = $state(false);
  let programs = $state<AppAudioSource[]>([]);
  let choice = $state<AudioChoice>(settings.current.shareAudio ? "window" : "none");

  $effect(() => {
    const bridge = window.palaver.appAudio;
    if (!bridge) return;
    void (async () => {
      try {
        const status = await bridge.available();
        if (!status.available) return;
        programs = await bridge.sources();
        appAudio = true;
      } catch {
        // Unavailable: plain screen audio only.
      }
    })();
  });

  function setChoice(e: Event & { currentTarget: HTMLSelectElement }): void {
    const v = e.currentTarget.value;
    choice = v === "none" || v === "window" ? v : Number(v);
    // Remembered: share audio on/off.
    if (typeof choice !== "number") void settings.update({ shareAudio: choice === "window" });
  }

  function setResolution(e: Event & { currentTarget: HTMLSelectElement }): void {
    void settings.update({ shareResolution: e.currentTarget.value as ShareResolution });
  }

  function setFps(e: Event & { currentTarget: HTMLSelectElement }): void {
    void settings.update({ shareFps: Number(e.currentTarget.value) as ShareFps });
  }

  function setAudio(e: Event & { currentTarget: HTMLInputElement }): void {
    void settings.update({ shareAudio: e.currentTarget.checked });
  }

  function nameOf(s: ScreenSource): string {
    if (!s.screen) return s.name;
    return s.screen.count > 1 ? t("picker.screen", { n: s.screen.index }) : t("picker.entireScreen");
  }
</script>

<Modal title={t("picker.title")} wide onClose={onCancel}>
  {#if sources === null}
    <!-- The design system's LoadingArea. -->
    <div class="pv-loadarea" role="status" aria-live="polite" style:min-height="160px">
      <span class="pv-spinner pv-spinner--lg" aria-hidden="true"></span>
      {t("picker.loading")}
    </div>
  {:else}
    {#if sources.length === 0}
      <p class="hint">{t("picker.none")}</p>
    {/if}
    <div class="grid">
      {#each sources as s (s.id)}
        <button type="button" class="source focusable" onclick={() => { onPick(s.id, choice); }}>
          <img src={s.thumbnail} alt="" />
          <span>{nameOf(s)}</span>
        </button>
      {/each}
    </div>
  {/if}
  <div class="options">
    <label class="field">
      {t("share.resolution")}
      <select value={settings.current.shareResolution} onchange={setResolution}>
        {#each shareResolutions as r (r)}<option value={r}>{t(`share.resolution.${r}`)}</option>{/each}
      </select>
    </label>
    <label class="field">
      {t("share.fps")}
      <select value={String(settings.current.shareFps)} onchange={setFps}>
        {#each shareFpsChoices as f (f)}<option value={String(f)}>{t(`share.fps.${String(f) as "15" | "30" | "60"}`)}</option>{/each}
      </select>
    </label>
    {#if appAudio && audioAllowed}
      <label class="field">
        <span class="label">{t("share.appAudio")} <Badge tone="brass">{t("common.experimental")}</Badge></span>
        <select value={String(choice)} onchange={setChoice}>
          <option value="none">{t("share.appAudioNone")}</option>
          <option value="window">{t("share.appAudioWindow")}</option>
          {#each programs as p (p.pid)}<option value={String(p.pid)}>{p.name}</option>{/each}
        </select>
      </label>
    {:else}
      <label class="check">
        <input type="checkbox" checked={canAudio && settings.current.shareAudio} disabled={!canAudio} onchange={setAudio} />
        {t("share.audio")}
      </label>
    {/if}
  </div>
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--secondary" onclick={onCancel}>{t("common.cancel")}</button>
  {/snippet}
</Modal>

<style>
  .options {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--space-2) var(--space-4);
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    font: 500 var(--pv-ts-label) var(--pv-sans);
  }

  .label {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
  }

  .check {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font: 500 var(--pv-ts-label) var(--pv-sans);
  }

  .check input {
    width: 18px;
    height: 18px;
    accent-color: var(--brass);
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: var(--space-3);
  }

  .source {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-2);
    text-align: left;
    background: var(--bg-200);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    color: var(--fg);
    cursor: pointer;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .source:hover {
      background: var(--bg-400);
    }
  }

  .source img {
    width: 100%;
    aspect-ratio: 16 / 9;
    object-fit: contain;
    background: var(--coal);
    border-radius: var(--pv-radius-sm);
  }

  .source span {
    font: 500 var(--pv-ts-label) var(--pv-sans);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
