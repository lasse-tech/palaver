<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { backupKeysText } from "../lib/account";
  import type { BackupKey } from "../lib/e2ee";
  import { t } from "../lib/i18n.svelte";

  interface Props {
    keys: BackupKey[];
    username: string;
    server: string;
    finishLabel: string;
    busy: boolean;
    error: string;
    onFinish: () => void;
    onBack?: (() => void) | undefined;
  }

  let { keys, username, server, finishLabel, busy, error, onFinish, onBack }: Props = $props();

  let copied = $state(false);
  let saved = $state(false);
  let confirmed = $state(false);

  // Confirm enabled after copying or saving.
  const secured = $derived(copied || saved);
  const text = $derived(backupKeysText(username, server, keys, t("backup.fileHeading")));

  async function copy(): Promise<void> {
    await window.palaver.copyText(text);
    copied = true;
  }

  async function save(): Promise<void> {
    if (await window.palaver.saveTextFile(t("backup.fileName"), text)) saved = true;
  }
</script>

<div class="backup">
  <h2 class="title-md">{t("backup.title")}</h2>
  <p class="lead">{t("backup.lead")}</p>

  <ol class="keys">
    {#each keys as k (k.code)}
      <li><code>{k.code}</code></li>
    {/each}
  </ol>

  <div class="buttons">
    <button type="button" class="pv-btn pv-btn--secondary" onclick={copy}>
      {copied ? t("backup.copied") : t("backup.copy")}
    </button>
    <button type="button" class="pv-btn pv-btn--secondary" onclick={save}>
      {saved ? t("backup.saved") : t("backup.save")}
    </button>
  </div>

  <label class="confirm">
    <input type="checkbox" bind:checked={confirmed} disabled={!secured} />
    <span>{t("backup.confirm")}</span>
  </label>

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  <div class="actions">
    {#if onBack}
      <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={onBack}>{t("backup.back")}</button>
    {/if}
    <button type="button" class="pv-btn pv-btn--primary" disabled={!confirmed || !secured || busy} onclick={onFinish}>
      {finishLabel}
    </button>
  </div>
</div>

<style>
  .backup {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }

  .lead {
    margin: 0;
    color: var(--fg-muted);
    font: 400 var(--pv-ts-label) var(--pv-sans);
  }

  .keys {
    margin: 0;
    padding: var(--space-3) var(--space-3) var(--space-3) var(--space-6);
    background: var(--bg-300);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }

  /* Mono, selectable. */
  code {
    font: 500 var(--pv-ts-code) var(--pv-mono);
    letter-spacing: 0.02em;
    user-select: all;
  }

  li::marker {
    color: var(--fg-muted);
    font: 500 12px/20px var(--pv-mono);
  }

  .buttons,
  .actions {
    display: flex;
    gap: var(--space-2);
  }

  .actions {
    justify-content: flex-end;
  }

  .confirm {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font: 500 var(--pv-ts-label) var(--pv-sans);
  }

  .confirm input {
    width: 18px;
    height: 18px;
    accent-color: var(--brass);
  }

  .confirm input:disabled + span {
    color: var(--fg-muted);
  }
</style>
