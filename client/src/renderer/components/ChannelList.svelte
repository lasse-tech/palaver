<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { SidebarGroup } from "../../shared/bridge";
  import { type Channel, type ChannelKind, shownTitle } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { t } from "../lib/i18n.svelte";
  import type { MainContext } from "../lib/main-context";
  import { fold } from "../lib/motion";
  import { pointer } from "../lib/pointer.svelte";
  import { settings } from "../lib/settings.svelte";
  import { sortable } from "../lib/sortable";
  import { guestPrefix, type Voice } from "../lib/voice.svelte";
  import ChannelItem, { type Participant } from "./ui/ChannelItem.svelte";
  import DirectItem from "./ui/DirectItem.svelte";
  import GroupHead from "./ui/GroupHead.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";
  import Badge from "./ui/Badge.svelte";

  // The sidebar's channels: pending queue, direct messages, text and voice channels, admin buttons.

  type AdminDialog = "pending" | "direct" | "invite" | "roles";

  interface Props {
    ctx: MainContext;
    voice: Voice;
    /** Who is in the own call. */
    participants: Participant[];
    /** The text channel open in the middle, also behind the stage. */
    selectedId: number | null;
    stageShown: boolean;
    phone: boolean;
    unreadCount: (c: Channel) => number;
    pendingCount: number;
    /** The open profile's trigger key. */
    profileKey: string | null;
    /** The channel whose menu is open. */
    menuChannelId: number | null;
    onSelect: (c: Channel) => void;
    onJoin: (c: Channel) => void;
    onOpenChat: (c: Channel) => void;
    onChannelMenu: (c: Channel, x: number, y: number) => void;
    onPerson: (identity: string, anchor: HTMLElement) => void;
    onPersonMenu: (identity: string, x: number, y: number) => void;
    onCreate: (kind: ChannelKind) => void;
    onReorder: (kind: ChannelKind, ids: number[]) => void;
    onDialog: (dialog: AdminDialog) => void;
  }

  let {
    ctx,
    voice,
    participants,
    selectedId,
    stageShown,
    phone,
    unreadCount,
    pendingCount,
    profileKey,
    menuChannelId,
    onSelect,
    onJoin,
    onOpenChat,
    onChannelMenu,
    onPerson,
    onPersonMenu,
    onCreate,
    onReorder,
    onDialog,
  }: Props = $props();

  const pending = $derived(ctx.me.user.pending);
  const manage = $derived(ctx.can("manage_channels"));
  const textChannels = $derived(ctx.channels.filter((c) => c.kind === "text" && !c.direct));
  /** Most recent conversation first. */
  const directChannels = $derived(
    ctx.channels.filter((c) => c.direct).sort((a, b) => (b.last_message_id ?? 0) - (a.last_message_id ?? 0) || b.id - a.id),
  );
  const voiceChannels = $derived(ctx.channels.filter((c) => c.kind === "voice"));
  /** Phones list the channels before the direct messages (#55). */
  const sectionOrder = $derived<SidebarGroup[]>(phone ? ["text", "voice", "direct"] : ["direct", "text", "voice"]);
  /** Folded sections (kept in the settings). */
  const collapsed = $derived(new Set(settings.current.collapsed));

  function toggleGroup(g: SidebarGroup): void {
    const next = collapsed.has(g)
      ? settings.current.collapsed.filter((x) => x !== g)
      : [...settings.current.collapsed, g];
    settings.update({ collapsed: next }).catch((err: unknown) => {
      console.warn("save collapsed", err);
    });
  }

  /** Folded sections show only the open channel, unread ones and the joined voice channel. */
  function shownIn(g: SidebarGroup, c: Channel): boolean {
    if (!collapsed.has(g)) return true;
    if (g === "voice") return voice.channel?.id === c.id;
    return selectedId === c.id || unreadCount(c) > 0;
  }

  /** Who is in a voice channel the user is not in, from the member and guest lists. */
  function othersIn(c: Channel): Participant[] {
    const members = ctx.members.flatMap((m) =>
      m.voice?.channel_id === c.id
        ? [
            {
              identity: String(m.id),
              name: m.display_name,
              isLocal: m.id === ctx.me.user.id,
              avatar: avatars.url(ctx.api, m.id, m.avatar_version),
              speaking: false,
              muted: m.voice.muted,
              live: m.voice.sharing,
              camera: m.voice.camera ?? false,
              title: shownTitle(m),
            },
          ]
        : [],
    );
    const guests = ctx.guests.flatMap((g) =>
      g.voice.channel_id === c.id
        ? [
            {
              identity: `${guestPrefix}${String(g.id)}`,
              name: g.display_name,
              isLocal: false,
              avatar: undefined,
              speaking: false,
              muted: g.voice.muted,
              live: g.voice.sharing,
              camera: g.voice.camera ?? false,
              guest: true,
            },
          ]
        : [],
    );
    return [...members, ...guests];
  }
</script>

<div class="channel-list">
  {#if ctx.can("admin") && pendingCount > 0}
    <button type="button" class="pv-channel pending" onclick={() => { onDialog("pending"); }}>
      <span class="pv-channel__name">{t("admin.pending")}</span>
      <Badge tone="count">{pendingCount > 99 ? "99+" : String(pendingCount)}</Badge>
    </button>
  {/if}
  {#each sectionOrder as section (section)}
    {#if section === "direct"}
      {#if !pending}
        <div class="group">
          <GroupHead label={t("main.directMessages")} folded={collapsed.has("direct")} onToggle={() => { toggleGroup("direct"); }} />
          {#if ctx.can("send_messages")}
            <IconButton icon="plus" size="sm" label={t("main.newDirect")} onclick={() => { onDialog("direct"); }} />
          {/if}
        </div>
        {#each directChannels.filter((c) => shownIn("direct", c)) as c (c.id)}
          <div in:fold out:fold={{ out: true }}>
          <DirectItem
            name={c.name}
            avatar={c.peer ? avatars.url(ctx.api, c.peer.id, c.peer.avatar_version) : undefined}
            active={selectedId === c.id && !stageShown}
            unread={unreadCount(c)}
            onclick={() => {
              onSelect(c);
            }}
          />
          </div>
        {/each}
      {/if}
    {:else if section === "text"}
      <div class="group">
        <GroupHead label={t("main.textChannels")} folded={collapsed.has("text")} onToggle={() => { toggleGroup("text"); }} />
        {#if manage}
          <IconButton icon="plus" size="sm" label={t("main.addTextChannel")} onclick={() => { onCreate("text"); }} />
        {/if}
      </div>
      <div
        class="sortable"
        use:sortable={{
          group: "text",
          ids: textChannels.map((c) => c.id),
          enabled: manage,
          onmove: (ids) => { onReorder("text", ids); },
        }}
      >
        {#each textChannels.filter((c) => shownIn("text", c)) as c (c.id)}
          <div data-sort-id={c.id} draggable={manage && !pointer.touch ? "true" : undefined} in:fold out:fold={{ out: true }}>
            <ChannelItem
              kind="text"
              name={c.name}
              locked={c.private ?? false}
              active={selectedId === c.id && !stageShown}
              unread={unreadCount(c)}
              onclick={() => { onSelect(c); }}
              oncontext={(x: number, y: number) => { onChannelMenu(c, x, y); }}
              menuOpen={menuChannelId === c.id}
            />
          </div>
        {/each}
      </div>
    {:else}
      {#if !pending}
        <div class="group">
          <GroupHead label={t("main.voiceChannels")} folded={collapsed.has("voice")} onToggle={() => { toggleGroup("voice"); }} />
          {#if manage}
            <IconButton icon="plus" size="sm" label={t("main.addVoiceChannel")} onclick={() => { onCreate("voice"); }} />
          {/if}
        </div>
      {/if}
      <div
        class="sortable"
        use:sortable={{
          group: "voice",
          ids: voiceChannels.map((c) => c.id),
          enabled: manage,
          onmove: (ids) => { onReorder("voice", ids); },
        }}
      >
        {#each voiceChannels.filter((c) => shownIn("voice", c)) as c (c.id)}
          <div data-sort-id={c.id} draggable={manage && !pointer.touch ? "true" : undefined} in:fold out:fold={{ out: true }}>
            <ChannelItem
              kind="voice"
              name={c.name}
              locked={c.private ?? false}
              active={(voice.channel?.id === c.id && stageShown) || (selectedId === c.id && !stageShown)}
              disabled={!ctx.canIn(c, "connect") || voice.connecting}
              participants={voice.channel?.id === c.id ? participants : othersIn(c)}
              limit={c.user_limit ?? 0}
              onpersonmenu={pending ? undefined : onPersonMenu}
              onperson={pending ? undefined : onPerson}
              openPerson={profileKey}
              onclick={() => { onJoin(c); }}
              onchat={pending ? undefined : () => { onOpenChat(c); }}
              oncontext={(x: number, y: number) => { onChannelMenu(c, x, y); }}
              menuOpen={menuChannelId === c.id}
            />
          </div>
        {/each}
      </div>
    {/if}
  {/each}

  {#if ctx.can("admin")}
    <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm invite" onclick={() => { onDialog("invite"); }}>
      <Icon name="plus" size={16} />
      {t("main.invite")}
    </button>
    <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm invite" onclick={() => { onDialog("roles"); }}>
      <Icon name="sliders" size={16} />
      {t("main.roles")}
    </button>
  {/if}
</div>

<style>
  .channel-list {
    flex: 1;
    overflow: auto;
    padding: var(--space-2) var(--space-3) var(--space-4);
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .sortable {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .sortable:empty {
    display: none;
  }

  /* Drag and drop: the moved entry fades, a line marks the drop. */
  .sortable :global(.sort-dragging) {
    opacity: 0.4;
  }

  .sortable :global(.sort-before) {
    box-shadow: 0 -2px 0 var(--focus);
  }

  .sortable :global(.sort-after) {
    box-shadow: 0 2px 0 var(--focus);
  }

  .group {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin: var(--space-4) 0 var(--space-1) var(--space-2);
    min-height: 32px;
  }

  .group:first-child {
    margin-top: var(--space-2);
  }

  .invite {
    margin-top: var(--space-5);
    align-self: flex-start;
  }

  .pending {
    margin-top: var(--space-2);
    color: var(--fg);
  }
</style>
