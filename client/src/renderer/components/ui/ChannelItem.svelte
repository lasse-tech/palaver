<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts" module>
  export interface Participant {
    identity: string;
    name: string;
    /** Local user; "(you)" suffix. */
    isLocal: boolean;
    /** Profile picture URL, if loaded. */
    avatar: string | undefined;
    speaking: boolean;
    muted: boolean;
    live: boolean;
    /** The camera is on. */
    camera: boolean;
    /** A guest without account (#170). */
    guest?: boolean;
    /** Title next to the name (components/ui/UserTitle). */
    title?: string | undefined;
  }
</script>

<script lang="ts">
  import { t } from "../../lib/i18n.svelte";
  import { pointer } from "../../lib/pointer.svelte";
  import Avatar from "./Avatar.svelte";
  import UserTitle from "./UserTitle.svelte";
  import Badge from "./Badge.svelte";
  import GuestBadge from "./GuestBadge.svelte";
  import { unreadLabel } from "../../lib/format";
  import EmojiText from "./EmojiText.svelte";
  import Icon from "./Icon.svelte";
  import IconButton from "./IconButton.svelte";

  interface Props {
    kind: "text" | "voice";
    name: string;
    active?: boolean;
    /** Unread messages from others (0: none); count badge. */
    unread?: number;
    disabled?: boolean;
    /** Hidden from the default role; lock icon. */
    locked?: boolean;
    participants?: Participant[];
    /** Voice: user limit, shown as (x/y); 0: none. */
    limit?: number;
    /** Person context menu at viewport x, y. */
    onpersonmenu?: ((identity: string, x: number, y: number) => void) | undefined;
    /** Click on a person: profile; unset: menu. */
    onperson?: ((identity: string, anchor: HTMLElement) => void) | undefined;
    /** Open profile's trigger key; "voice:<identity>" for a person here. */
    openPerson?: string | null;
    onclick: () => void;
    /** Channel context menu at viewport x, y. */
    oncontext?: ((x: number, y: number) => void) | undefined;
    /** Channel menu open; row stays marked. */
    menuOpen?: boolean;
    /** Voice: chat button (opens the chat without joining). */
    onchat?: (() => void) | undefined;
  }

  let {
    kind,
    name,
    active = false,
    unread = 0,
    disabled = false,
    locked = false,
    participants = [],
    limit = 0,
    onpersonmenu,
    onperson,
    openPerson = null,
    onclick,
    oncontext,
    menuOpen = false,
    onchat,
  }: Props = $props();

  function onContextMenu(e: MouseEvent): void {
    if (!oncontext) return;
    e.preventDefault();
    // Menu key (no position): open below the row.
    if (e.clientX === 0 && e.clientY === 0 && e.currentTarget instanceof HTMLElement) {
      const r = e.currentTarget.getBoundingClientRect();
      oncontext(r.left + 16, r.bottom);
    } else oncontext(e.clientX, e.clientY);
  }
</script>

<div class="pv-channel-wrap">
  <div class={["row", menuOpen && "menu-open", onchat && "has-tools", pointer.touch && "touch"]}>
    <!-- Disabled voice channel: no menu. -->
    <button
      type="button"
      class={["pv-channel", active && "pv-channel--active", unread > 0 && !active && "pv-channel--unread"]}
      aria-current={active ? "page" : undefined}
      {disabled}
      {onclick}
      oncontextmenu={onContextMenu}
    >
      <Icon name={kind === "voice" ? "speaker" : "hash"} size={18} />
      <span class="pv-channel__name"><EmojiText text={name} /></span>
      {#if kind === "voice" && limit > 0}
        <span class={["pv-channel__limit", participants.length >= limit && "pv-channel__limit--full"]}>({participants.length}/{limit})</span>
      {/if}
      {#if locked}
        <Icon name="lock" size={14} label={t("main.private")} class="pv-channel__lock" />
      {/if}
      {#if unread > 0 && !active}
        <Badge tone="count"><span aria-hidden="true">{unreadLabel(unread)}</span><span class="pv-visually-hidden">{t("main.unreadCount", { count: unreadLabel(unread) })}</span></Badge>
      {/if}
    </button>
    {#if onchat}
      <span class="tools">
        <IconButton icon="message" size="sm" label={t("main.openChat", { name })} onclick={onchat} />
      </span>
    {/if}
  </div>
  {#if kind === "voice" && participants.length > 0}
    <ul class="pv-channel__people">
      {#each participants as p (p.identity)}
        <li class={["pv-channel__person", p.speaking && "pv-channel__person--speaking"]}>
          {#if onpersonmenu}
            <!-- Click: profile; right click / menu key: context menu. -->
            {@const open = openPerson === `voice:${p.identity}`}
            <button
              type="button"
              class={["person", open && "open"]}
              aria-haspopup={onperson ? "dialog" : "menu"}
              aria-expanded={onperson ? open : undefined}
              onclick={(e) => {
                if (onperson) {
                  onperson(p.identity, e.currentTarget);
                  return;
                }
                const r = e.currentTarget.getBoundingClientRect();
                onpersonmenu(p.identity, r.left + 16, r.bottom);
              }}
              oncontextmenu={(e) => {
                e.preventDefault();
                onpersonmenu(p.identity, e.clientX, e.clientY);
              }}
            >
              <Avatar name={p.name} src={p.avatar} size="sm" speaking={p.speaking} />
              <span class="person-name">{p.isLocal ? `${p.name} (${t("main.you")})` : p.name}</span>
            {#if p.guest}<GuestBadge />{/if}
            {#if p.title}<UserTitle title={p.title} />{/if}
            {#if p.live}<Badge tone="live">{t("voice.liveBadge")}</Badge>{/if}
            {#if p.camera}<Icon name="video" size={14} label={t("voice.cameraIsOn")} />{/if}
            {#if p.muted}<Icon name="mic-off" size={14} label={t("voice.muted")} />{/if}
            </button>
          {:else}
            <Avatar name={p.name} src={p.avatar} size="sm" speaking={p.speaking} />
            <span class="person-name">{p.isLocal ? `${p.name} (${t("main.you")})` : p.name}</span>
            {#if p.guest}<GuestBadge />{/if}
            {#if p.title}<UserTitle title={p.title} />{/if}
            {#if p.live}<Badge tone="live">{t("voice.liveBadge")}</Badge>{/if}
            {#if p.camera}<Icon name="video" size={14} label={t("voice.cameraIsOn")} />{/if}
            {#if p.muted}<Icon name="mic-off" size={14} label={t("voice.muted")} />{/if}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .row {
    position: relative;
  }

  .pv-channel:disabled {
    cursor: default;
    opacity: 0.45;
  }

  /* Voice chat button at the row's end, shown on hover/focus (lib/pointer). */
  .tools {
    position: absolute;
    right: 0;
    top: 0;
    bottom: 0;
    display: flex;
    align-items: center;
    opacity: 0;
  }

  .row .pv-channel {
    min-width: 0;
  }

  .tools:focus-within,
  .row:not(.touch):hover .tools {
    opacity: 1;
  }

  .row.has-tools:not(.touch):hover .pv-channel,
  .row.has-tools:focus-within .pv-channel {
    padding-right: calc(32px + var(--space-1));
  }

  /* Touch: button always shown beside the row. */
  .row.touch {
    display: flex;
    align-items: center;
  }

  .row.touch .tools {
    position: static;
    opacity: 1;
  }

  /* Row marked while the menu is open. */
  .menu-open .pv-channel {
    background: var(--bg-400);
  }

  /* Person button styled like the row. */
  .person {
    display: flex;
    align-items: center;
    gap: inherit;
    flex: 1;
    min-width: 0;
    padding: 0;
    border: 0;
    border-radius: var(--pv-radius-sm);
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }

  .person:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .person:hover .person-name {
      color: var(--fg);
    }
  }

  /* Open profile: marked like an author's name. */
  .person.open .person-name {
    color: var(--fg);
    text-decoration: underline;
    text-underline-offset: 3px;
  }

  .person-name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
