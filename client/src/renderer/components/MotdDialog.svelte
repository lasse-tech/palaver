<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";

  import type { MotdDismiss, MotdTone } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import Modal from "./Modal.svelte";

  interface Props {
    channelName: string;
    /** Current text; empty if none or unreadable. */
    initial: string;
    exists: boolean;
    initialDismiss: MotdDismiss;
    initialTone: MotdTone;
    onSave: (text: string, dismiss: MotdDismiss, tone: MotdTone) => Promise<void>;
    onClear: () => Promise<void>;
    onClose: () => void;
  }

  let { channelName, initial, exists, initialDismiss, initialTone, onSave, onClear, onClose }: Props = $props();

  const dismissals: { id: MotdDismiss; label: "motd.dismissAuto" | "motd.dismissAck" | "motd.dismissNever" }[] = [
    { id: "auto", label: "motd.dismissAuto" },
    { id: "ack", label: "motd.dismissAck" },
    { id: "never", label: "motd.dismissNever" },
  ];
  const tones: { id: MotdTone; label: "motd.toneBrass" | "motd.toneLive" | "motd.tonePulse" | "motd.toneNone" }[] = [
    { id: "brass", label: "motd.toneBrass" },
    { id: "live", label: "motd.toneLive" },
    { id: "pulse", label: "motd.tonePulse" },
    { id: "none", label: "motd.toneNone" },
  ];

  /** Server limit (server/internal/api/motd.go). */
  const maxLength = 2000;

  // Draft, seeded from the current text.
  let text = $state(untrack(() => initial));
  let dismiss = $state(untrack(() => initialDismiss));
  let tone = $state(untrack(() => initialTone));
  let busy = $state(false);
  let error = $state("");

  async function run(action: () => Promise<void>): Promise<void> {
    busy = true;
    error = "";
    try {
      await action();
      onClose();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={t("motd.editTitle", { channel: channelName })} {onClose}>
  <label class="field">
    <span class="sr-only">{t("motd.title")}</span>
    <textarea rows="6" maxlength={maxLength} bind:value={text} data-autofocus></textarea>
  </label>
  <span class="hint">{t("motd.hint", { max: maxLength })}</span>
  <fieldset class="choice">
    <legend>{t("motd.dismissTitle")}</legend>
    {#each dismissals as d (d.id)}
      <label>
        <input type="radio" name="motd-dismiss" value={d.id} bind:group={dismiss} />
        <span>{t(d.label)}</span>
      </label>
    {/each}
  </fieldset>
  <fieldset class="choice">
    <legend>{t("motd.toneTitle")}</legend>
    {#each tones as c (c.id)}
      <label>
        <input type="radio" name="motd-tone" value={c.id} bind:group={tone} />
        <span class={["pv-motd-swatch", `pv-motd-swatch--${c.id}`]} aria-hidden="true"></span>
        <span>{t(c.label)}</span>
      </label>
    {/each}
  </fieldset>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    {#if exists}
      <button type="button" class="pv-btn pv-btn--ghost remove" disabled={busy} onclick={() => void run(onClear)}>
        {t("motd.remove")}
      </button>
    {/if}
    <button type="button" class="pv-btn pv-btn--secondary" disabled={busy} onclick={onClose}>{t("common.cancel")}</button>
    <button
      type="button"
      class="pv-btn pv-btn--primary"
      disabled={busy || !text.trim()}
      onclick={() => void run(() => onSave(text.trim(), dismiss, tone))}
    >
      {t("motd.save")}
    </button>
  {/snippet}
</Modal>

<style>
  .field {
    display: flex;
    flex-direction: column;
  }

  textarea {
    resize: vertical;
    min-height: 120px;
    padding: var(--space-2);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    background: var(--bg-300);
    color: var(--fg);
    font: 400 var(--pv-ts-body) var(--pv-sans);
  }

  textarea:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  .choice {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin: 0;
    padding: 0;
    border: 0;
  }

  legend {
    margin-bottom: var(--space-2);
    font: 600 var(--pv-ts-label) var(--pv-sans);
  }

  .choice label {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font: 400 var(--pv-ts-control) var(--pv-sans);
    cursor: pointer;
  }

  .choice input {
    width: auto;
    margin: 0;
    flex: none;
  }

  .remove {
    margin-right: auto;
    color: var(--live);
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
</style>
