<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api, Member } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { t } from "../lib/i18n.svelte";
  import Modal from "./Modal.svelte";
  import Avatar from "./ui/Avatar.svelte";

  // Picks a member to write a direct message to; the user themselves first.

  interface Props {
    api: Api;
    members: Member[];
    /** The user themselves, listed first. */
    meId: number;
    onPick: (userId: number) => void;
    onClose: () => void;
  }

  let { api, members, meId, onPick, onClose }: Props = $props();

  let query = $state("");

  const shown = $derived(
    members
      .filter((m) => {
        const q = query.trim().toLowerCase();
        return !q || m.display_name.toLowerCase().includes(q);
      })
      .sort((a, b) => Number(b.id === meId) - Number(a.id === meId) || a.display_name.localeCompare(b.display_name)),
  );
</script>

<Modal title={t("direct.title")} {onClose}>
  <input
    type="search"
    bind:value={query}
    placeholder={t("direct.search")}
    aria-label={t("direct.search")}
    data-autofocus
  />
  <ul class="members">
    {#each shown as m (m.id)}
      <li>
        <button
          type="button"
          class="pv-channel"
          onclick={() => {
            onPick(m.id);
          }}
        >
          <Avatar name={m.display_name} src={avatars.url(api, m.id, m.avatar_version)} size="sm" />
          <span class="pv-channel__name">{m.id === meId ? t("direct.self", { name: m.display_name }) : m.display_name}</span>
        </button>
      </li>
    {:else}
      <li class="none">{t("direct.none")}</li>
    {/each}
  </ul>
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--ghost" onclick={onClose}>{t("common.cancel")}</button>
  {/snippet}
</Modal>

<style>
  input {
    width: 100%;
  }

  .members {
    list-style: none;
    /* Room for the rows' focus ring, aligned with the search field. */
    margin: calc(var(--space-2) - 4px) -4px -4px;
    padding: 4px;
    max-height: 320px;
    overflow: auto;
  }

  .members .pv-channel {
    gap: var(--space-2);
  }

  .none {
    padding: var(--space-2);
    color: var(--fg-muted);
  }
</style>
