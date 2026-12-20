<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import Modal from "./Modal.svelte";

  // Sign-out confirmation.

  interface Props {
    /** User's current voice channel, if any. */
    channel?: string | null;
    onConfirm: () => void;
    onClose: () => void;
  }

  let { channel = null, onConfirm, onClose }: Props = $props();
</script>

<Modal title={t("signOut.title")} {onClose}>
  <p class="lead">{t("signOut.lead")}</p>
  {#if channel}<p class="lead">{t("signOut.call", { channel })}</p>{/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--ghost" onclick={onClose}>{t("common.cancel")}</button>
    <button
      type="button"
      class="pv-btn pv-btn--primary"
      data-autofocus
      onclick={() => {
        onClose();
        onConfirm();
      }}
    >
      {t("main.signOut")}
    </button>
  {/snippet}
</Modal>

<style>
  .lead {
    margin: 0;
    color: var(--fg-muted);
  }
</style>
