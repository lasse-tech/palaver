<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api, DoganInfo } from "../lib/api";
  import { askLater, doganConsentText } from "../lib/dogan";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import Modal from "./Modal.svelte";

  // Dogan consent dialog for the server owner (docs/dogan.md).

  interface Props {
    api: Api;
    /** Opened from the switch: no "later". */
    enabling?: boolean;
    /** Decision made; info is the server's new state. */
    onDecided?: (info: DoganInfo) => void;
    onClose: () => void;
  }

  let { api, enabling = false, onDecided, onClose }: Props = $props();

  let busy = $state(false);
  let error = $state("");

  async function decide(agree: boolean): Promise<void> {
    busy = true;
    error = "";
    try {
      const info = await api.setDogan(agree, doganConsentText, api.server);
      onDecided?.(info);
      onClose();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  function later(): void {
    if (!enabling) askLater(api.server);
    onClose();
  }
</script>

<Modal title={t("dogan.consentTitle")} onClose={later}>
  <p class="lead">{t("dogan.consentLead")}</p>
  <p class="text">{t("dogan.consentWhat")}</p>
  <p class="text">{t("dogan.consentNot")}</p>
  <p class="text">{t("dogan.consentWithdraw")}</p>
  <p class="text">
    <button type="button" class="linklike" onclick={() => void window.palaver.openExternal(t("dogan.privacyUrl"))}>
      {t("dogan.privacy")}
    </button>
  </p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    {#if enabling}
      <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={later}>{t("common.cancel")}</button>
    {:else}
      <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={later}>{t("dogan.later")}</button>
      <button type="button" class="pv-btn pv-btn--secondary" disabled={busy} onclick={() => void decide(false)}>
        {t("dogan.decline")}
      </button>
    {/if}
    <button type="button" class="pv-btn pv-btn--primary" disabled={busy} data-autofocus onclick={() => void decide(true)}>
      {t("dogan.agree")}
    </button>
  {/snippet}
</Modal>

<style>
  .lead {
    margin: 0;
  }

  .text {
    margin: 0;
    color: var(--fg-muted);
  }
</style>
