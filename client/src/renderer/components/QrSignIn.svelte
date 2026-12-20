<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { SignedIn } from "../lib/account";
  import { startLink } from "../lib/device-link";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import { type DrawnQr, drawQr } from "../lib/qr";
  import Modal from "./Modal.svelte";
  import Notice from "./ui/Notice.svelte";

  // Sign-in by QR code, scanned with the Android app (lib/device-link.ts).

  interface Props {
    server: string;
    onSignedIn: (session: SignedIn) => Promise<void>;
    onClose: () => void;
  }

  let { server, onSignedIn, onClose }: Props = $props();

  let qr = $state<DrawnQr | null>(null);
  let error = $state("");

  $effect(() => {
    const abort = new AbortController();
    void (async () => {
      try {
        const link = await startLink(server, abort.signal);
        qr = drawQr(link.code);
        const session = await link.signedIn;
        if (!abort.signal.aborted) await onSignedIn(session);
      } catch (err) {
        if (!abort.signal.aborted) error = errorText(err);
      }
    })();
    return () => {
      abort.abort();
    };
  });
</script>

<Modal title={t("login.qr")} ready={qr !== null || error !== ""} {onClose}>
  {#if error}
    <Notice tone="warning">{error}</Notice>
  {:else if qr}
    <svg class="qr" viewBox="0 0 {qr.size} {qr.size}" shape-rendering="crispEdges" role="img" aria-label={t("login.qr")}>
      <path d={qr.path} />
    </svg>
  {/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--ghost" onclick={onClose}>{t("common.cancel")}</button>
  {/snippet}
</Modal>

<style>
  /* Dark modules on light in every theme: scanners read nothing else reliably. */
  .qr {
    display: block;
    align-self: center;
    width: min(320px, 100%);
    height: auto;
    border-radius: var(--pv-radius-md);
    background: #fff;
    fill: #000;
  }
</style>
