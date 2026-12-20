<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";

  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import Modal from "./Modal.svelte";

  interface Props {
    channelName: string;
    /** Current text; empty if none or unreadable. */
    initial: string;
    exists: boolean;
    /** Current message awaits the member's confirmation. */
    initialAck: boolean;
    encrypted: boolean;
    onSave: (text: string, requireAck: boolean) => Promise<void>;
    onClear: () => Promise<void>;
    onClose: () => void;
  }

  let { channelName, initial, exists, initialAck, encrypted, onSave, onClear, onClose }: Props = $props();

  /** Server limit (server/internal/api/motd.go). */
  const maxLength = 2000;

  // Draft, seeded from the current text.
  let text = $state(untrack(() => initial));
  let requireAck = $state(untrack(() => initialAck));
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
  <p class="lead">{t(encrypted ? "motd.leadEncrypted" : "motd.leadPlain")}</p>
  <label class="field">
    <span class="sr-only">{t("motd.title")}</span>
    <textarea rows="6" maxlength={maxLength} bind:value={text} data-autofocus></textarea>
  </label>
  <span class="hint">{t("motd.hint", { max: maxLength })}</span>
  <fieldset class="choice">
    <legend>{t("motd.dismissTitle")}</legend>
    <label>
      <input type="radio" name="motd-dismiss" value={false} bind:group={requireAck} />
      <span>{t("motd.dismissAuto")}</span>
    </label>
    <label>
      <input type="radio" name="motd-dismiss" value={true} bind:group={requireAck} />
      <span>{t("motd.dismissAck")}</span>
    </label>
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
      onclick={() => void run(() => onSave(text.trim(), requireAck))}
    >
      {t("motd.save")}
    </button>
  {/snippet}
</Modal>

<style>
  .lead {
    margin: 0;
    font: 400 var(--pv-ts-label) var(--pv-sans);
    color: var(--fg-muted);
  }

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
    align-items: flex-start;
    gap: var(--space-2);
    font: 400 var(--pv-ts-control) var(--pv-sans);
    cursor: pointer;
  }

  .choice input {
    width: auto;
    margin-top: 3px;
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
