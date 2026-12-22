<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { type Api, type Channel, type Member, type Role, shownTitle } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { t } from "../lib/i18n.svelte";
  import Avatar from "./ui/Avatar.svelte";
  import BotBadge from "./ui/BotBadge.svelte";
  import UserTitle from "./ui/UserTitle.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";
  import Popover from "./ui/Popover.svelte";

  // Member profile popover (design system: ProfilePopover).

  interface Props {
    api: Api;
    member: Member;
    channels: Channel[];
    /** Roles if readable; else empty. */
    roles: Role[];
    /** Own profile. */
    self: boolean;
    /** Show the login name. */
    showUsername: boolean;
    anchor: HTMLElement;
    /** Popover side. */
    placement: "left" | "right";
    onClose: () => void;
    onEdit?: (() => void) | undefined;
    /** Own profile, where the device can scan: signs another device in by its QR code. */
    onLinkDevice?: (() => void) | undefined;
    /** Shows the code that signs the phone in (devices without a scanner). */
    onPhoneCode?: (() => void) | undefined;
    onMessage?: (() => void) | undefined;
    onMention?: (() => void) | undefined;
    /** 1:1 call; video only where the camera is allowed. */
    onCall?: ((video: boolean) => void) | undefined;
    canVideo?: boolean;
  }

  let {
    api,
    member: m,
    channels,
    roles,
    self,
    showUsername,
    anchor,
    placement,
    onClose,
    onEdit,
    onLinkDevice,
    onPhoneCode,
    onMessage,
    onMention,
    onCall,
    canVideo = false,
  }: Props = $props();

  const voiceChannel = $derived(m.voice ? channels.find((c) => c.id === m.voice?.channel_id) : undefined);
  /** Member roles; admin roles in brass. */
  const memberRoles = $derived(roles.filter((r) => m.role_ids.includes(r.id)));
  // Invisible shows as offline for others.
  const presence = $derived(m.status);

  const hasActions = $derived(self ? onEdit !== undefined || onPhoneCode !== undefined : onMessage !== undefined || onMention !== undefined);

  /** Runs the action, then closes the card; closing first would drop the member the action reads. */
  function act(run: () => void): void {
    run();
    onClose();
  }
</script>

<Popover {anchor} {placement} {onClose} labelledBy="profile-card-name" label={t("profile.of", { name: m.display_name })}>
  <div class="pv-profile">
    <div class="pv-profile__head">
      <Avatar name={m.display_name} src={avatars.url(api, m.id, m.avatar_version)} size="lg" {presence} />
      <div class="pv-profile__who">
        <h2 class="pv-profile__name" id="profile-card-name">
          {m.display_name}{#if self}<span class="pv-profile__you">{` (${t("profile.you")})`}</span>{/if}
          {#if m.bot}<BotBadge />{/if}
        </h2>
        {#if shownTitle(m)}<div class="title-line"><UserTitle title={shownTitle(m) ?? ""} /></div>{/if}
        <!-- Login name. -->
        {#if showUsername && m.username}<div class="pv-profile__user">@{m.username}</div>{/if}
        <div class="pv-profile__status">
          <span class="pv-profile__presence">{t(`status.${presence}`)}</span>
          {#if m.activity && presence !== "offline"}
            <span class="pv-profile__custom">{t("members.playing", { game: m.activity })}</span>
          {/if}
          {#if m.status_text}<span class="pv-profile__custom">{m.status_text}</span>{/if}
        </div>
      </div>
      {#if onCall && !self}
        {@const call = onCall}
        <div class="calls">
          <IconButton icon="phone" size="sm" label={t("call.voice")} onclick={() => { act(() => { call(false); }); }} />
          {#if canVideo}
            <IconButton icon="video" size="sm" label={t("call.video")} onclick={() => { act(() => { call(true); }); }} />
          {/if}
        </div>
      {/if}
    </div>
    {#if voiceChannel !== undefined || memberRoles.length > 0}
      <div class="pv-profile__facts">
        {#if voiceChannel}
          <div class="pv-profile__voice">
            <Icon name="speaker" size={16} />
            <span class="pv-profile__voicetext">{t("members.inVoice", { channel: voiceChannel.name })}</span>
            {#if m.voice !== null && (m.voice.muted || m.voice.server_muted)}
              <span class="pv-profile__muted"><Icon name="mic-off" size={14} />{t("profile.mutedShort")}</span>
            {/if}
          </div>
        {/if}
        {#if memberRoles.length > 0}
          <ul class="pv-profile__roles" aria-label={t("profile.roles")}>
            {#each memberRoles as r (r.id)}
              <li>
                <span class={["pv-badge", r.permissions.includes("admin") ? "pv-badge--brass" : "pv-badge--neutral"]}>{r.name}</span>
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    {/if}
    {#if hasActions}
      <div class="pv-profile__actions">
        {#if self}
          {#if onEdit}
            <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" onclick={() => { act(onEdit); }}>
              <Icon name="pencil" size={16} />{t("profile.edit")}
            </button>
          {/if}
          {#if onLinkDevice}
            <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" onclick={() => { act(onLinkDevice); }}>
              <Icon name="monitor" size={16} />{t("security.linkDevice")}
            </button>
          {/if}
          {#if onPhoneCode}
            <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" onclick={() => { act(onPhoneCode); }}>
              <Icon name="camera" size={16} />{t("phone.title")}
            </button>
          {/if}
        {:else}
          {#if onMessage}
            <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" onclick={() => { act(onMessage); }}>
              <Icon name="send" size={16} />{t("member.direct")}
            </button>
          {/if}
          {#if onMention}
            <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" onclick={() => { act(onMention); }}>
              {t("member.mention")}
            </button>
          {/if}

        {/if}
      </div>
    {/if}
  </div>
</Popover>

<style>
  .calls {
    display: flex;
    flex: none;
    gap: var(--space-1);
  }

  .title-line {
    display: flex;
    min-width: 0;
  }
</style>
