<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import type { MinutesSession } from "../lib/minutes-session.svelte";
  import Modal from "./Modal.svelte";
  import ContextMenu from "./ui/ContextMenu.svelte";

  // The minutes' template menu and end confirmation.

  interface Props {
    session: MinutesSession;
  }

  let { session }: Props = $props();
</script>

{#if session.menu}
  <ContextMenu
    x={session.menu.x}
    y={session.menu.y}
    alignEnd
    label={t("minutes.templates")}
    items={session.templateItems}
    onClose={() => (session.menu = null)}
  />
{/if}
{#if session.endAsk}
  <Modal title={t("minutes.endTitle")} onClose={() => (session.endAsk = false)}>
    <p class="lead">{t(session.canPost() ? "minutes.endLead" : "minutes.endLeadNoPost")}</p>
    {#snippet actions()}
      <button type="button" class="pv-btn pv-btn--ghost" onclick={() => (session.endAsk = false)}>{t("common.cancel")}</button>
      <button
        type="button"
        class="pv-btn pv-btn--danger"
        onclick={() => {
          session.end();
        }}>{t("minutes.end")}</button
      >
    {/snippet}
  </Modal>
{/if}
