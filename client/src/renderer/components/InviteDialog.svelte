<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api, Channel, Invite, InviteCreator, OpenGuestInvite, OpenInvite, Role } from "../lib/api";
  import { shortDateTime } from "../lib/format";
  import { errorText } from "../lib/messages";
  import { t } from "../lib/i18n.svelte";
  import Modal from "./Modal.svelte";
  import BotBadge from "./ui/BotBadge.svelte";
  import Checkbox from "./ui/Checkbox.svelte";
  import Segmented from "./ui/Segmented.svelte";

  interface Props {
    api: Api;
    /** Voice channels a guest invite can lead to (#170). */
    voiceChannels: Channel[];
    onClose: () => void;
  }

  let { api, voiceChannels, onClose }: Props = $props();

  type Kind = "member" | "guest";

  /** Guest invites: lifetime choices in hours. */
  const guestHours = [1, 24, 72, 168] as const;
  /** Guest invites: uses; the server allows up to 100. */
  const guestUses = [1, 5, 10, 25, 100] as const;

  let kind = $state<Kind>("member");
  let invite = $state<Invite | null>(null);
  /** The invite made is a guest invite: shown as a link. */
  let guestInvite = $state(false);
  let busy = $state(false);
  let copied = $state(false);
  let error = $state("");
  let roles = $state<Role[]>([]);
  /** Role name; empty: the server's default role. */
  let role = $state("");
  /** Bot invite. */
  let bot = $state(false);
  let channelId = $state(0);
  let speak = $state(true);
  let screenShare = $state(false);
  let camera = $state(false);
  let hours = $state<number>(24);
  let uses = $state<number>(10);

  let loaded = $state(false);
  /** Usable invites of both kinds, without codes. */
  let openMembers = $state<OpenInvite[]>([]);
  let openGuests = $state<OpenGuestInvite[]>([]);

  async function loadOpen(): Promise<void> {
    [openMembers, openGuests] = await Promise.all([api.invites(), api.guestInvites()]);
  }

  $effect(() => {
    Promise.all([
      api.roles().then((r) => {
        roles = r;
        role = r.find((x) => x.is_default)?.name ?? "";
      }),
      loadOpen(),
    ])
      .catch((err: unknown) => {
        error = errorText(err);
      })
      .finally(() => (loaded = true));
  });

  async function revoke(id: number, guest: boolean): Promise<void> {
    busy = true;
    error = "";
    try {
      await (guest ? api.revokeGuestInvite(id) : api.revokeInvite(id));
      await loadOpen();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  const creatorName = (c: InviteCreator): string => c?.display_name ?? t("invite.commandLine");
  const terms = (v: { created_by: InviteCreator; uses: number; max_uses: number; expires_at: string }): string =>
    [creatorName(v.created_by), `${String(v.uses)}/${String(v.max_uses)}`, t("invite.until", { at: shortDateTime(v.expires_at) })].join(" · ");
  const rights = (v: OpenGuestInvite): string =>
    [v.speak && t("invite.speak"), v.screen_share && t("invite.screenShare"), v.camera && t("invite.camera")].filter(Boolean).join(", ") ||
    t("invite.listenOnly");

  // First voice channel until one is chosen; again if the chosen one goes.
  $effect(() => {
    if (!voiceChannels.some((c) => c.id === channelId)) channelId = voiceChannels[0]?.id ?? 0;
  });

  async function create(): Promise<void> {
    busy = true;
    error = "";
    try {
      if (kind === "guest") {
        invite = await api.createGuestInvite(channelId, speak, screenShare, camera, uses, hours);
      } else {
        invite = await api.createInvite(role, 1, 72, bot);
      }
      guestInvite = kind === "guest";
      copied = false;
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  /** What is handed out: the code, or for guests the web client's link (code in the fragment, never sent to nginx). */
  const shared = $derived(invite ? (guestInvite ? `${api.server}/#guest=${invite.code}` : invite.code) : "");

  async function copy(): Promise<void> {
    if (!shared) return;
    await window.palaver.copyText(shared);
    copied = true;
  }

  const hoursLabel = (h: number): string => (h % 24 === 0 ? t("invite.days", { n: h / 24 }) : t("invite.hours", { n: h }));
</script>

<Modal title={t("invite.title")} ready={loaded} {onClose}>
  {#if !invite}
    <Segmented
      label={t("invite.kind")}
      value={kind}
      options={[
        { value: "member", label: t("invite.member") },
        { value: "guest", label: t("invite.guest"), disabled: voiceChannels.length === 0 },
      ]}
      onChange={(k: Kind) => (kind = k)}
    />
    {#if kind === "member"}
      {#if roles.length > 1}
        <label class="field">
          {t("invite.role")}
          <select bind:value={role}>
            {#each roles as r (r.id)}
              <option value={r.name}>{r.name}</option>
            {/each}
          </select>
        </label>
      {/if}
      <Checkbox label={t("invite.bot")} checked={bot} onchange={(on: boolean) => (bot = on)} />
    {:else}
      <label class="field">
        {t("invite.channel")}
        <select bind:value={channelId}>
          {#each voiceChannels as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </label>
      <Checkbox label={t("invite.speak")} checked={speak} onchange={(on: boolean) => (speak = on)} />
      <Checkbox label={t("invite.screenShare")} checked={screenShare} onchange={(on: boolean) => (screenShare = on)} />
      <Checkbox label={t("invite.camera")} checked={camera} onchange={(on: boolean) => (camera = on)} />
      <div class="limits">
        <label class="field">
          {t("invite.valid")}
          <select bind:value={hours}>
            {#each guestHours as h (h)}
              <option value={h}>{hoursLabel(h)}</option>
            {/each}
          </select>
        </label>
        <label class="field">
          {t("invite.uses")}
          <select bind:value={uses}>
            {#each guestUses as n (n)}
              <option value={n}>{n}</option>
            {/each}
          </select>
        </label>
      </div>
    {/if}
    <h3 class="overline">{t("invite.open")}</h3>
    {#if (kind === "guest" ? openGuests : openMembers).length === 0}
      <p class="empty">{t("invite.openNone")}</p>
    {:else}
      <ul class="open">
        {#if kind === "guest"}
          {#each openGuests as v (v.id)}
            <li class="pv-row pv-row--static">
              <span class="pv-row__text">
                <span class="pv-row__label">{v.channel.name}</span>
                <span class="pv-row__summary">{rights(v)} · {terms(v)}</span>
              </span>
              <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" disabled={busy} onclick={() => revoke(v.id, true)}>
                {t("invite.revoke")}
              </button>
            </li>
          {/each}
        {:else}
          {#each openMembers as v (v.id)}
            <li class="pv-row pv-row--static">
              <span class="pv-row__text">
                <span class="pv-row__label">{v.role.name} {#if v.bot}<BotBadge />{/if}</span>
                <span class="pv-row__summary">{terms(v)}</span>
              </span>
              <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" disabled={busy} onclick={() => revoke(v.id, false)}>
                {t("invite.revoke")}
              </button>
            </li>
          {/each}
        {/if}
      </ul>
    {/if}
  {:else}
    <label class="field">
      {guestInvite ? t("invite.link") : t("invite.code")}
      <span class="code-row">
        <input class="code" readonly value={shared} onfocus={(e) => { e.currentTarget.select(); }} />
        <button type="button" class="pv-btn pv-btn--secondary" onclick={copy}>
          {copied ? t("invite.copied") : t("invite.copy")}
        </button>
      </span>
      <span class="hint">
        {guestInvite ? t("invite.guestTerms", { uses, valid: hoursLabel(hours) }) : t("invite.terms")}
      </span>
    </label>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--secondary" onclick={onClose}>{t("common.close")}</button>
    {#if !invite}
      <button type="button" class="pv-btn pv-btn--primary" disabled={busy} onclick={create}>{t("invite.create")}</button>
    {/if}
  {/snippet}
</Modal>

<style>
  .code-row {
    display: flex;
    gap: var(--space-2);
  }

  .code {
    font: 500 var(--pv-ts-mono-sm) var(--pv-mono);
  }

  .open {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .empty {
    margin: 0;
    color: var(--fg-muted);
  }

  .limits {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-3);
  }
</style>
