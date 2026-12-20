<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  import type { Api, User } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { unreadLabel } from "../lib/format";
  import { t } from "../lib/i18n.svelte";
  import type { Voice } from "../lib/voice.svelte";
  import Avatar from "./ui/Avatar.svelte";
  import Badge from "./ui/Badge.svelte";
  import IconButton from "./ui/IconButton.svelte";
  import ServerIcon from "./ui/ServerIcon.svelte";

  // The sidebar folded to a rail: unfold, the server (or the server rail's servers, #135), the call, the own account.

  interface Props {
    api: Api;
    voice: Voice;
    /** The server rail, embedded (several servers); else the server's picture. */
    servers?: Snippet<[boolean]> | undefined;
    user: User;
    serverName: string;
    serverIconVersion: number | null;
    /** All unread messages together. */
    unread: number;
    canSpeak: boolean;
    canHear: boolean;
    profileOpen: boolean;
    onExpand: () => void;
    onServer: () => void;
    onProfile: (anchor: HTMLElement) => void;
    onLeave: () => void;
    run: (action: () => Promise<void>) => Promise<void>;
  }

  let {
    api,
    voice,
    servers,
    user,
    serverName,
    serverIconVersion,
    unread,
    canSpeak,
    canHear,
    profileOpen,
    onExpand,
    onServer,
    onProfile,
    onLeave,
    run,
  }: Props = $props();
</script>

<div class="rail-bar">
  <span class="rail-expand">
    <IconButton icon="panel-left" size="sm" label={t("main.navExpand")} onclick={onExpand} />
    {#if unread > 0}
      <span class="rail-count">
        <Badge tone="count"><span aria-hidden="true">{unreadLabel(unread)}</span><span class="pv-visually-hidden">{t("main.unreadCount", { count: unreadLabel(unread) })}</span></Badge>
      </span>
    {/if}
  </span>
  {#if servers}
    <span class="rail-sep"></span>
    {@render servers(true)}
  {:else}
    <button type="button" class="rail-server" title={serverName} onclick={onServer}>
      <ServerIcon src={avatars.serverIcon(api, serverIconVersion)} size={32} />
    </button>
  {/if}
  {#if voice.channel}
    <div class="rail-call" role="group" aria-label={t("main.inVoice", { name: voice.channel.name })}>
      {#if canSpeak}
        <IconButton
          icon={voice.micOn ? "mic" : "mic-off"}
          size="sm"
          label={voice.micOn ? t("voice.mute") : t("voice.unmute")}
          detail={voice.micDevice ? t("voice.micDevice", { device: voice.micDevice }) : undefined}
          pressed={!voice.micOn}
          disabled={voice.micMissing}
          onclick={() => run(() => voice.toggleMic())}
        />
      {/if}
      {#if canHear}
        <IconButton
          icon={voice.deafened ? "headphones-off" : "headphones"}
          size="sm"
          label={voice.deafened ? t("voice.undeafen") : t("voice.deafen")}
          pressed={voice.deafened}
          onclick={() => run(() => voice.toggleDeafen())}
        />
      {/if}
      <IconButton icon="phone-off" size="sm" class="leave" label={t("voice.leave")} onclick={onLeave} />
    </div>
  {/if}
  <button
    type="button"
    class="rail-me"
    title={user.display_name}
    aria-haspopup="dialog"
    aria-expanded={profileOpen}
    onclick={(e) => {
      onProfile(e.currentTarget);
    }}
  >
    <Avatar name={user.display_name} src={avatars.url(api, user.id, user.avatar_version)} size="md" />
  </button>
</div>

<style>
  .rail-bar {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-3) 0;
  }

  .rail-server,
  .rail-me {
    padding: 0;
    border: 0;
    border-radius: var(--pv-radius-md);
    background: none;
    cursor: pointer;
  }

  .rail-me {
    margin-top: auto;
  }

  .rail-sep {
    width: 32px;
    height: 1px;
    flex: none;
    background: var(--line);
  }

  .rail-expand {
    position: relative;
  }

  /* Unread count on the unfold button. */
  .rail-count {
    position: absolute;
    top: -6px;
    right: -10px;
    pointer-events: none;
  }

  .rail-call {
    margin-top: auto;
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }

  .rail-call + .rail-me {
    margin-top: var(--space-2);
  }

  .rail-server:focus-visible,
  .rail-me:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
</style>
