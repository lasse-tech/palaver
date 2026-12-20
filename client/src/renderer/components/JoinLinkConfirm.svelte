<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { SignedIn } from "../lib/account";
  import { hostOf } from "../lib/api";
  import { claimJoin, type JoinCode } from "../lib/device-link";
  import { t } from "../lib/i18n.svelte";
  import { localNetwork } from "../lib/local-network.svelte";
  import { errorText } from "../lib/messages";
  import Modal from "./Modal.svelte";
  import Notice from "./ui/Notice.svelte";

  // A sign-in code that reached the app as a link (Android: palaver-join: from the camera app): asks first, as any web
  // page or app can fire such a link (docs/e2ee.md, "Signing in the phone").

  interface Props {
    code: JoinCode;
    onDone: (session: SignedIn) => Promise<void>;
    onClose: () => void;
  }

  let { code, onDone, onClose }: Props = $props();

  let busy = $state(false);
  let error = $state("");

  async function join(): Promise<void> {
    busy = true;
    error = "";
    try {
      await localNetwork.ensure([hostOf(code.server)]);
      await onDone(await claimJoin(code));
      onClose();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={t("joinLink.title")} {onClose}>
  <p class="lead">{t("joinLink.confirm", { server: new URL(code.server).host })}</p>
  {#if error}<Notice tone="warning">{error}</Notice>{/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={onClose}>{t("common.cancel")}</button>
    <button type="button" class="pv-btn pv-btn--primary" disabled={busy} onclick={() => void join()}>
      {t("joinLink.signIn")}
    </button>
  {/snippet}
</Modal>

<style>
  .lead {
    margin: 0;
    font: 400 var(--pv-ts-body) var(--pv-sans);
  }
</style>
