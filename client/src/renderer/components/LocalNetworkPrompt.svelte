<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import Modal from "./Modal.svelte";

  // Android 17 (#17): explains local-network access before the system asks.

  interface Props {
    /** true: go ahead and ask; false: cancel. */
    answer: (go: boolean) => void;
  }

  let { answer }: Props = $props();
</script>

<Modal title={t("localNet.title")} onClose={() => { answer(false); }}>
  <p class="prompt">{t("localNet.body")}</p>
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--secondary" onclick={() => { answer(false); }}>
      {t("common.cancel")}
    </button>
    <button type="button" class="pv-btn pv-btn--primary" onclick={() => { answer(true); }}>
      {t("localNet.allow")}
    </button>
  {/snippet}
</Modal>

<style>
  .prompt {
    margin: 0;
  }
</style>
