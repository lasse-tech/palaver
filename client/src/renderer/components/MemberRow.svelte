<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { type Api, type Channel, type Member, shownTitle } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { t } from "../lib/i18n.svelte";
  import Avatar from "./ui/Avatar.svelte";
  import BotBadge from "./ui/BotBadge.svelte";
  import Icon from "./ui/Icon.svelte";

  interface Props {
    api: Api;
    member: Member;
    /** For the member's voice channel name. */
    channels: Channel[];
    /** Click: open profile. */
    onopen: (anchor: HTMLElement) => void;
    /** Profile is open. */
    open: boolean;
    /** Context menu at a point. */
    oncontext: (x: number, y: number) => void;
  }

  let { api, member: m, channels, onopen, open, oncontext }: Props = $props();

  function onContextMenu(e: MouseEvent): void {
    e.preventDefault();
    // Menu key: open beside the row.
    if (e.clientX === 0 && e.clientY === 0 && e.currentTarget instanceof HTMLElement) {
      const r = e.currentTarget.getBoundingClientRect();
      oncontext(r.left, r.bottom);
    } else oncontext(e.clientX, e.clientY);
  }

  const title = $derived(shownTitle(m));
  const channelName = (id: number): string => channels.find((c) => c.id === id)?.name ?? "";
</script>

<li class={[(m.status === "offline" || m.status === "invisible") && "away"]}>
  <button
    type="button"
    class={["member", open && "open"]}
    aria-haspopup="dialog"
    aria-expanded={open}
    title={m.display_name}
    onclick={(e) => {
      onopen(e.currentTarget);
    }}
    oncontextmenu={onContextMenu}
  >
    <Avatar
      name={m.display_name}
      src={avatars.url(api, m.id, m.avatar_version)}
      size="md"
      presence={m.status}
    />
    <span class="names">
      <span class="line">
        <span class="display">{m.display_name}</span>
        {#if m.bot}<BotBadge />{/if}
      </span>
      {#if m.voice}
        <span class="meta">
          <Icon name={m.voice.muted ? "mic-off" : "speaker"} size={14} />
          {channels.find((c) => c.id === m.voice?.channel_id)?.direct
            ? t("members.inCall")
            : t("members.inVoice", { channel: channelName(m.voice.channel_id) })}
        </span>
      {:else if m.activity && m.status !== "offline"}
        <!-- Current game (Bridge.currentGame). -->
        <span class="meta" title={t("members.playing", { game: m.activity })}>{t("members.playing", { game: m.activity })}</span>
      {:else if title}
        <!-- Title; the status line only in the profile card. -->
        <span class="meta" {title}>{title}</span>
      {:else if m.bot && m.status_text}
        <span class="meta" title={m.status_text}>{m.status_text}</span>
      {:else if m.status === "idle" || m.status === "dnd" || m.status === "invisible"}
        <span class="meta">{t(`status.${m.status}`)}</span>
      {/if}
    </span>
  </button>
</li>

<style>
  .member {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    width: 100%;
    padding: var(--space-1) var(--space-2);
    border-radius: var(--pv-radius-sm);
  }

  /* Row button. */
  .member {
    border: 0;
    background: transparent;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .member:hover {
      background: var(--bg-400);
    }
  }

  /* Profile open (MemberRow expanded). */
  .member.open {
    background: var(--bg-400);
  }

  .member.open :global(.pv-presence) {
    border-color: var(--bg-400);
  }

  .member:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  /* Offline members. */
  .away .display {
    color: var(--fg-muted);
  }

  .away :global(.pv-avatar__face) {
    opacity: 0.5;
  }

  .names {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .line {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    min-width: 0;
  }

  .display {
    font: 500 var(--pv-ts-label) var(--pv-sans);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .meta {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
