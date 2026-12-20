<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api } from "../lib/api";
  import { cancelJoin, offerJoin } from "../lib/device-link";
  import { t } from "../lib/i18n.svelte";
  import { keyringOf } from "../lib/keyring.svelte";
  import { errorText } from "../lib/messages";
  import { type DrawnQr, drawQr } from "../lib/qr";
  import { calls } from "../lib/servers.svelte";
  import Modal from "./Modal.svelte";
  import Notice from "./ui/Notice.svelte";

  // Signs the phone in to this account: the code carries the sign-in itself, scanning is enough (lib/device-link.ts).

  interface Props {
    api: Api;
    onClose: () => void;
  }

  let { api, onClose }: Props = $props();

  /** A new code before the link expires on the server (five minutes). */
  const renewMs = 4 * 60_000;

  let qr = $state<DrawnQr | null>(null);
  let error = $state("");
  /** Never on a shared screen: the code is the account. */
  const sharing = $derived(calls.holder?.voice.sharing ?? false);

  $effect(() => {
    const identity = keyringOf(api).identity;
    if (!identity) return;
    let stopped = false;
    let shown: string | null = null;
    const offer = (): void => {
      offerJoin(api, identity)
        .then(({ id, code }) => {
          if (stopped) {
            cancelJoin(api, id);
            return;
          }
          if (shown) cancelJoin(api, shown);
          shown = id;
          qr = drawQr(code);
        })
        .catch((err: unknown) => {
          if (!stopped) error = errorText(err);
        });
    };
    offer();
    const timer = setInterval(offer, renewMs);
    return () => {
      stopped = true;
      clearInterval(timer);
      if (shown) cancelJoin(api, shown);
    };
  });
</script>

<Modal title={t("phone.title")} ready={qr !== null || error !== ""} {onClose}>
  {#if error}
    <Notice tone="warning">{error}</Notice>
  {:else if sharing}
    <Notice tone="warning">{t("phone.sharing")}</Notice>
  {:else if qr}
    <svg class="qr" viewBox="0 0 {qr.size} {qr.size}" shape-rendering="crispEdges" role="img" aria-label={t("phone.title")}>
      <path d={qr.path} />
    </svg>
  {/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--ghost" onclick={onClose}>{t("common.close")}</button>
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
