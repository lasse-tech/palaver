<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";

  import { type Api, type Channel, type Member, type Role, statusTextMax, titleMax } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { errorText } from "../lib/messages";
  import { t } from "../lib/i18n.svelte";
  import Modal from "./Modal.svelte";
  import Avatar from "./ui/Avatar.svelte";

  interface Props {
    api: Api;
    member: Member;
    channels: Channel[];
    /** Admins manage roles, bans and accounts. */
    isAdmin: boolean;
    /** May moderate in the member's voice channel. */
    canModerateVoice: boolean;
    /** The own account: no ban, no removal, no voice moderation. */
    self?: boolean;
    onChanged: () => Promise<void>;
    onClose: () => void;
  }

  let { api, member: m, channels, isAdmin, canModerateVoice, self = false, onChanged, onClose }: Props = $props();

  let roles = $state<Role[]>([]);
  let roleIds = $state<number[]>([]);
  let confirm = $state<"ban" | "remove" | null>(null);
  let busy = $state(false);
  let error = $state("");
  let saved = $state(false);
  /** Bot status line draft. */
  let statusDraft = $state(untrack(() => m.status_text));
  let statusSaved = $state(false);
  /** Title given by an admin, without a role's. */
  const givenTitle = $derived(m.title_from_role ? "" : (m.title ?? ""));
  let titleDraft = $state(untrack(() => (m.title_from_role ? "" : (m.title ?? ""))));
  let titleSaved = $state(false);

  const voiceChannel = $derived(m.voice ? channels.find((c) => c.id === m.voice?.channel_id) : undefined);

  /** Roles loaded (admins). */
  let loaded = $state(false);

  $effect(() => {
    if (!isAdmin) {
      loaded = true;
      return;
    }
    roleIds = [...m.role_ids];
    api
      .roles()
      .then((r) => {
        roles = r;
      })
      .catch((err: unknown) => {
        error = errorText(err);
      })
      .finally(() => (loaded = true));
  });

  async function run(action: () => Promise<void>, close = false): Promise<void> {
    busy = true;
    error = "";
    saved = false;
    try {
      await action();
      await onChanged();
      if (close) onClose();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  function toggleRole(id: number, on: boolean): void {
    roleIds = on ? [...roleIds, id] : roleIds.filter((r) => r !== id);
  }

  const saveRoles = (): Promise<void> =>
    run(async () => {
      await api.setUserRoles(m.id, roleIds);
      saved = true;
    });

  const mute = (muted: boolean): Promise<void> =>
    run(async () => {
      if (m.voice) await api.muteInVoice(m.voice.channel_id, m.id, muted);
    }, true);

  const kick = (): Promise<void> =>
    run(async () => {
      if (m.voice) await api.kickFromVoice(m.voice.channel_id, m.id);
    }, true);

  const saveStatus = (text: string): Promise<void> =>
    run(async () => {
      await api.setBotStatusText(m.id, text);
      statusDraft = text;
      statusSaved = true;
    });

  const saveTitle = (text: string): Promise<void> =>
    run(async () => {
      await api.setUserTitle(m.id, text);
      titleDraft = text;
      titleSaved = true;
    });

  const ban = (): Promise<void> => run(() => api.banUser(m.id), true);
  const remove = (): Promise<void> => run(() => api.deleteUser(m.id), true);
</script>

<Modal title={m.display_name} ready={loaded} {onClose}>
  <div class="who">
    <Avatar name={m.display_name} src={avatars.url(api, m.id, m.avatar_version)} size="lg" presence={m.status} />
    {#if m.username}<span class="hint">@{m.username}</span>{/if}
  </div>

  {#if m.voice && voiceChannel && canModerateVoice && !self}
    <section>
      <h3 class="overline">{t("member.voice", { channel: voiceChannel.name })}</h3>
      {#if m.voice.server_muted}<p class="hint">{t("member.mutedByMod")}</p>{/if}
      <div class="row">
        <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" disabled={busy} onclick={() => mute(!m.voice?.server_muted)}>
          {m.voice.server_muted ? t("member.unmute") : t("member.mute")}
        </button>
        <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" disabled={busy} onclick={kick}>
          {t("member.kick")}
        </button>
      </div>
    </section>
  {/if}

  {#if isAdmin && m.bot}
    <!-- Bot status. -->
    <form
      class="section"
      novalidate
      onsubmit={(e) => {
        e.preventDefault();
        void saveStatus(statusDraft.trim());
      }}
    >
      <label class="overline" for="bot-status">{t("member.botStatus")}</label>
      <div class="row">
        <input
          id="bot-status"
          class="grow"
          bind:value={statusDraft}
          maxlength={statusTextMax}
          placeholder={t("member.botStatusPlaceholder")}
          aria-describedby="bot-status-hint"
          oninput={() => (statusSaved = false)}
        />
        <button type="submit" class="pv-btn pv-btn--secondary pv-btn--sm" disabled={busy || statusDraft.trim() === m.status_text}>
          {statusSaved ? t("profile.statusTextSaved") : t("profile.statusTextSave")}
        </button>
        {#if m.status_text}
          <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" disabled={busy} onclick={() => void saveStatus("")}>
            {t("profile.statusTextRemove")}
          </button>
        {/if}
      </div>
      <span class="hint" id="bot-status-hint">{t("member.botStatusHint", { max: statusTextMax })}</span>
    </form>
  {/if}

  {#if isAdmin}
    <form
      class="section"
      novalidate
      onsubmit={(e) => {
        e.preventDefault();
        void saveTitle(titleDraft.trim());
      }}
    >
      <label class="overline" for="member-title">{t("member.title")}</label>
      <div class="row">
        <input
          id="member-title"
          class="grow"
          bind:value={titleDraft}
          maxlength={titleMax}
          placeholder={m.title_from_role ? m.title : undefined}
          aria-describedby="member-title-hint"
          oninput={() => (titleSaved = false)}
        />
        <button type="submit" class="pv-btn pv-btn--secondary pv-btn--sm" disabled={busy || titleDraft.trim() === givenTitle}>
          {titleSaved ? t("profile.statusTextSaved") : t("profile.statusTextSave")}
        </button>
        {#if givenTitle}
          <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" disabled={busy} onclick={() => void saveTitle("")}>
            {t("profile.statusTextRemove")}
          </button>
        {/if}
      </div>
      <span class="hint" id="member-title-hint">{t("member.titleHint", { max: titleMax })}</span>
    </form>

    <section>
      <h3 class="overline">{t("member.roles")}</h3>
      {#each roles as r (r.id)}
        <label class="check">
          <input
            type="checkbox"
            checked={roleIds.includes(r.id)}
            onchange={(e) => {
              toggleRole(r.id, e.currentTarget.checked);
            }}
          />
          <span>{r.name}</span>
        </label>
      {/each}
      <div class="row">
        <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" disabled={busy} onclick={saveRoles}>
          {t("member.saveRoles")}
        </button>
        {#if saved}<span class="hint" role="status">{t("roles.saved")}</span>{/if}
      </div>
    </section>

    {#if !self}
      <section>
        {#if confirm === "ban"}
          <p class="question">{t("member.banConfirm", { name: m.display_name })}</p>
          <div class="row">
            <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={() => (confirm = null)}>{t("common.cancel")}</button>
            <button type="button" class="pv-btn pv-btn--danger pv-btn--sm" disabled={busy} onclick={ban}>{t("member.banYes")}</button>
          </div>
        {:else if confirm === "remove"}
          <p class="question">{t("member.removeConfirm", { name: m.display_name })}</p>
          <div class="row">
            <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={() => (confirm = null)}>{t("common.cancel")}</button>
            <button type="button" class="pv-btn pv-btn--danger pv-btn--sm" disabled={busy} onclick={remove}>{t("member.removeYes")}</button>
          </div>
        {:else}
          <div class="row">
            <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm danger" onclick={() => (confirm = "ban")}>{t("member.ban")}</button>
            <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm danger" onclick={() => (confirm = "remove")}>{t("member.remove")}</button>
          </div>
        {/if}
      </section>
    {/if}
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--secondary" onclick={onClose}>{t("common.close")}</button>
  {/snippet}
</Modal>

<style>
  .who {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }

  section,
  .section {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  .grow {
    flex: 1;
    min-width: 0;
  }

  h3 {
    margin: 0;
  }

  .row {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex-wrap: wrap;
  }

  .check {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font: 400 var(--pv-ts-label) var(--pv-sans);
  }

  .check input {
    width: 16px;
    height: 16px;
    accent-color: var(--brass);
  }

  .question {
    margin: 0;
    font: 500 var(--pv-ts-label) var(--pv-sans);
    color: var(--live);
  }

  /* Destructive actions: live colour. */
  .danger {
    color: var(--live);
  }
</style>
