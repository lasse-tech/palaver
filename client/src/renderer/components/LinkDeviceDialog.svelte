<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api } from "../lib/api";
  import { approveLink, type LinkCode, parseLinkCode } from "../lib/device-link";
  import { t } from "../lib/i18n.svelte";
  import { keyringOf } from "../lib/keyring.svelte";
  import { ClientError, errorText } from "../lib/messages";
  import Modal from "./Modal.svelte";
  import Notice from "./ui/Notice.svelte";

  // Signs another device in by its QR code (lib/device-link.ts): scans at once (Android's code scanner), then asks.
  // Only where the bridge can scan.

  interface Props {
    api: Api;
    onClose: () => void;
  }

  let { api, onClose }: Props = $props();

  let code = $state<LinkCode | null>(null);
  let busy = $state(false);
  let error = $state("");
  let done = $state(false);

  $effect(() => {
    const scan = window.palaver.scanQrCode;
    if (!scan) {
      onClose();
      return;
    }
    void (async () => {
      try {
        const text = await scan();
        if (text === null) {
          onClose();
          return;
        }
        code = parseLinkCode(text);
        if (!code) error = errorText(new ClientError("error.deviceLinkInvalid"));
      } catch (err) {
        error = errorText(err);
      }
    })();
  });

  async function approve(): Promise<void> {
    const identity = keyringOf(api).identity;
    if (!code || !identity) return;
    busy = true;
    error = "";
    try {
      await approveLink(api, identity, code);
      done = true;
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

{#if code !== null || error !== ""}
  <Modal title={t("security.linkDevice")} {onClose}>
    {#if done}
      <p class="lead" role="status">{t("security.linkDone")}</p>
    {:else if code}
      <p class="lead">{t("security.linkConfirm", { server: new URL(code.server).host })}</p>
    {/if}
    {#if error}<Notice tone="warning">{error}</Notice>{/if}
    {#snippet actions()}
      {#if done || !code}
        <button type="button" class="pv-btn pv-btn--primary" onclick={onClose}>{t("common.close")}</button>
      {:else}
        <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={onClose}>{t("common.cancel")}</button>
        <button type="button" class="pv-btn pv-btn--primary" disabled={busy} onclick={() => void approve()}>
          {t("security.linkApprove")}
        </button>
      {/if}
    {/snippet}
  </Modal>
{/if}

<style>
  .lead {
    margin: 0;
    font: 400 var(--pv-ts-body) var(--pv-sans);
  }
</style>
