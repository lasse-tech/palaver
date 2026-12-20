<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from "svelte";

  import type { Api, User } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { dateTime } from "../lib/format";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import Modal from "./Modal.svelte";
  import Avatar from "./ui/Avatar.svelte";

  interface Props {
    api: Api;
    /** Called after every change, with the number still waiting. */
    onChanged: (pending: number) => void;
    onClose: () => void;
  }

  let { api, onChanged, onClose }: Props = $props();

  let users = $state<User[] | null>(null);
  let confirming = $state<number | null>(null);
  let busy = $state<number | null>(null);
  let error = $state("");

  async function load(): Promise<void> {
    try {
      users = await api.pendingUsers();
      onChanged(users.length);
    } catch (err) {
      error = errorText(err);
    }
  }

  onMount(() => {
    void load();
  });

  const loaded = $derived(users !== null || error !== "");

  async function decide(u: User, action: (id: number) => Promise<void>): Promise<void> {
    busy = u.id;
    error = "";
    try {
      await action(u.id);
      confirming = null;
      await load();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = null;
    }
  }
</script>

<Modal title={t("admin.pendingTitle")} ready={loaded} {onClose}>

  {#if users?.length === 0}
    <p class="hint">{t("admin.pendingNone")}</p>
  {/if}

  {#if users && users.length > 0}
    <ul>
      {#each users as u (u.id)}
        <li>
          <div class="who">
            <Avatar name={u.display_name} src={avatars.url(api, u.id, u.avatar_version)} size="md" />
            <span class="names">
              <span class="display">{u.display_name}</span>
              <span class="meta">@{u.username} · {t("admin.registeredAt", { at: dateTime(u.created_at) })}</span>
            </span>
          </div>
          {#if confirming === u.id}
            <div class="confirm" role="group" aria-label={t("admin.rejectConfirm")}>
              <span class="question">{t("admin.rejectConfirm")}</span>
              <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={() => (confirming = null)}>
                {t("common.cancel")}
              </button>
              <button
                type="button"
                class="pv-btn pv-btn--danger pv-btn--sm"
                disabled={busy === u.id}
                onclick={() => decide(u, (id) => api.rejectUser(id))}
              >
                {t("admin.rejectYes")}
              </button>
            </div>
          {:else}
            <div class="buttons">
              <button
                type="button"
                class="pv-btn pv-btn--ghost pv-btn--sm"
                disabled={busy === u.id}
                onclick={() => (confirming = u.id)}
              >
                {t("admin.reject")}
              </button>
              <button
                type="button"
                class="pv-btn pv-btn--primary pv-btn--sm"
                disabled={busy === u.id}
                onclick={() => decide(u, (id) => api.approveUser(id))}
              >
                {t("admin.approve")}
              </button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--secondary" data-autofocus onclick={onClose}>{t("common.close")}</button>
  {/snippet}
</Modal>

<style>
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    padding: var(--space-2) var(--space-3);
    border-radius: var(--pv-radius-md);
    background: var(--bg-200);
  }

  .who {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    min-width: 0;
  }

  .names {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .display {
    font: 600 var(--pv-ts-body) var(--pv-sans);
  }

  .meta {
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }

  .buttons,
  .confirm {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }

  .question {
    font: 500 var(--pv-ts-label) var(--pv-sans);
    color: var(--live);
  }
</style>
