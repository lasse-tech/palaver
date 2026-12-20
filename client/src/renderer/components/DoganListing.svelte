<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api, DoganInfo } from "../lib/api";
  import { doganListingText, outpostsUrl } from "../lib/dogan";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import Modal from "./Modal.svelte";

  // Owner consent to Dogan's public outpost list (docs/dogan.md).

  interface Props {
    api: Api;
    onDecided: (info: DoganInfo) => void;
    onClose: () => void;
  }

  let { api, onDecided, onClose }: Props = $props();

  let busy = $state(false);
  let error = $state("");

  async function agree(): Promise<void> {
    busy = true;
    error = "";
    try {
      onDecided(await api.setDoganListing(true, doganListingText));
      onClose();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  function open(url: string): void {
    void window.palaver.openExternal(url);
  }
</script>

<Modal title={t("dogan.listingTitle")} {onClose}>
  <p class="lead">{t("dogan.listingLead")}</p>
  <p class="text">{t("dogan.listingWhat")}</p>
  <p class="text">{t("dogan.listingAccess")}</p>
  <p class="text">{t("dogan.listingWithdraw")}</p>
  <p class="text links">
    <button type="button" class="linklike" onclick={() => {
        open(outpostsUrl);
      }}>{t("dogan.listView")}</button>
    <button type="button" class="linklike" onclick={() => {
        open(t("dogan.privacyUrl"));
      }}>{t("dogan.privacy")}</button>
  </p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={onClose}>{t("common.cancel")}</button>
    <button type="button" class="pv-btn pv-btn--primary" disabled={busy} data-autofocus onclick={() => void agree()}>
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

  .links {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-3);
  }
</style>
