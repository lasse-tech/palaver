<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { type Snippet, tick, untrack } from "svelte";
  import { SvelteSet } from "svelte/reactivity";

  import {
    type Api,
    type Channel,
    type Me,
    type Message,
    type MotdDismiss,
    type MotdTone,
    type Reaction,
    shownTitle,
  } from "../lib/api";
  import { maxFileBytes, maxFiles } from "../lib/attachments";
  import type { ForwardInfo } from "../lib/content";
  import { Draft } from "../lib/draft.svelte";
  import type { EventStream } from "../lib/events.svelte";
  import { i18n, t } from "../lib/i18n.svelte";
  import { keyringOf } from "../lib/keyring.svelte";
  import { encodeMentions, type Mentionable } from "../lib/markup";
  import { errorText } from "../lib/messages";
  import { appear } from "../lib/motion";
  import { Motd } from "../lib/motd.svelte";
  import { forwardMessage, messageContent, reactionContent, withNewestKey } from "../lib/outgoing";
  import { pointer } from "../lib/pointer.svelte";
  import { emojify } from "../lib/emoticons";
  import { firstLink } from "../lib/preview";
  import { settings } from "../lib/settings.svelte";
  import { dayLabel, decode, grouped, newDay, type Quote, type Shown } from "../lib/timeline";
  import Composer from "./Composer.svelte";
  import ForwardDialog from "./ForwardDialog.svelte";
  import MessageRow from "./MessageRow.svelte";
  import MessageSheet from "./MessageSheet.svelte";
  import Modal from "./Modal.svelte";
  import MotdCard from "./MotdCard.svelte";
  import MotdDialog from "./MotdDialog.svelte";
  import TextChannelHeader from "./TextChannelHeader.svelte";
  import BottomSheet from "./ui/BottomSheet.svelte";

  interface Props {
    api: Api;
    /** Server push for this channel. */
    events: EventStream;
    channel: Channel;
    me: Me;
    /** For @mentions; empty for pending accounts. */
    members: Mentionable[];
    /** Pending accounts read the landing channel, but do not write. */
    canSend: boolean;
    /** May upload files (attach_files); stored unencrypted. */
    canAttach?: boolean;
    /** Narrow column (voice channel chat): header icons instead of words. */
    compact?: boolean;
    /** The user has seen the channel up to a message. */
    onRead: (channelId: number, messageId: number) => void;
    /** Forward targets: encrypted channels the user may write to. */
    forwardTargets?: Channel[];
    /** Opens another channel at a message; false if the user cannot see it. */
    onOpenMessage?: ((channelId: number, messageId: number) => boolean) | undefined;
    /** Click on an author's name: their profile beside it (design system: ProfilePopover). */
    onAuthor?: ((authorId: number, anchor: HTMLElement, messageId: number) => void) | undefined;
    /** Open profile's trigger key; "chat:<message>" marks that author's name. */
    openAuthor?: string | null;
    /** Message to scroll to once loaded; onFocused reports it handled. */
    focusMessage?: number | null;
    onFocused?: (() => void) | undefined;
    /** Between timeline and composer: on phones the running call (CallPanel). */
    aboveComposer?: Snippet | undefined;
    /** Header's right end: the member list's toggle. */
    headerEnd?: Snippet | undefined;
  }

  let {
    api,
    events,
    channel,
    me,
    members,
    canSend,
    canAttach = false,
    compact = false,
    onRead,
    forwardTargets = [],
    onOpenMessage,
    onAuthor,
    openAuthor = null,
    focusMessage = null,
    onFocused,
    aboveComposer,
    headerEnd,
  }: Props = $props();

  /** The keys of this channel's server. */
  const ring = $derived(keyringOf(api));

  /** Poll interval without server push. */
  const pollMs = 3000;
  /** Poll interval with server push (safety net). */
  const pushedPollMs = 60_000;
  /** Server page size. */
  const pageSize = 50;
  /** Older pages loaded at most to reveal a message. */
  const revealPages = 20;

  let shown = $state<Shown[]>([]);
  /** Highest revision seen; polling asks for everything after it. */
  let rev = 0;
  let hasOlder = $state(false);
  /** Channel whose messages are loaded; reactive, unlike loaded. */
  let loadedFor = $state<number | null>(null);
  let noKey = $state(false);
  let sending = $state(false);
  let error = $state("");
  let list = $state<HTMLElement>();
  let composer = $state<{ focus: () => void }>();
  let editing = $state<{ id: number; text: string } | null>(null);
  let confirmDelete = $state<number | null>(null);
  let replying = $state<Shown | null>(null);
  /** Touch: message text shown selectable, for copying part of it. */
  let selecting = $state<string | null>(null);
  let picking = $state<number | null>(null);
  let flash = $state<number | null>(null);
  let forwarding = $state<Shown | null>(null);
  let forwardBusy = $state(false);
  let forwardError = $state("");
  /** Short note below the timeline. */
  let notice = $state("");
  /** Touch: message whose action sheet is open. */
  let sheetFor = $state<Shown | null>(null);
  /** Deletion from the sheet, awaiting confirmation. */
  let deleteAsk = $state<Shown | null>(null);
  let dragging = $state(false);
  /** Messages deleted while open; replies quote them as such. */
  const deletedIds = new SvelteSet<number>();
  /** Messages that came in while open: they slide in (touch). */
  const arrived = new SvelteSet<number>();
  let markedRead = 0;
  /** Counts channel loads; answers for an earlier one are dropped. */
  let generation = 0;
  /** First page shown; before that, polling would fetch history. */
  let loaded = false;
  let polling = false;
  let pollAgain = false;

  const draft = new Draft();
  const motd = new Motd();

  const encrypted = $derived(!channel.landing);
  /** Bot accounts: badge beside the name. */
  const bots = $derived(new Set(members.filter((x) => x.bot).map((x) => x.id)));
  const titles = $derived(
    new Map(members.flatMap((x) => {
      const shown = shownTitle(x);
      return shown ? [[x.id, shown] as const] : [];
    })),
  );
  const fileHint = $derived(t("file.hint", { mb: maxFileBytes / 1024 / 1024, max: maxFiles }));
  const canModerate = $derived((channel.permissions ?? me.permissions).includes("moderate"));
  const canReact = $derived(canSend && !(encrypted && noKey));
  const isAdmin = $derived(me.permissions.includes("admin"));
  const motdButton = $derived(
    motd.value && !motd.shown ? "show" : !motd.value && isAdmin && !channel.direct ? "set" : null,
  );
  const time = $derived(new Intl.DateTimeFormat(i18n.locale, { hour: "2-digit", minute: "2-digit" }));
  const day = $derived(
    new Intl.DateTimeFormat(i18n.locale, { weekday: "long", day: "numeric", month: "long", year: "numeric" }),
  );

  const open = (m: Message): Promise<Shown> => decode(ring, channel, me.user.id, m);

  function nearBottom(): boolean {
    const el = list;
    return !el || el.scrollHeight - el.scrollTop - el.clientHeight < 80;
  }

  async function scrollDown(): Promise<void> {
    await tick();
    if (list) list.scrollTop = list.scrollHeight;
  }

  /** Marks the newest shown message read while the window has focus. */
  function markRead(): void {
    const last = shown.at(-1)?.id ?? 0;
    if (last <= markedRead || !document.hasFocus()) return;
    markedRead = last;
    onRead(channel.id, last);
    api.markRead(channel.id, last).catch((err: unknown) => {
      console.warn("mark read", err);
    });
  }

  /** Loads the channel's keys and opens what was unreadable. */
  async function keysArrived(): Promise<void> {
    if (!encrypted || !ring.identity) return;
    await ring.load(channel.id);
    noKey = !ring.current(channel.id);
    shown = await Promise.all(shown.map((s) => (s.text === null ? open(s.raw) : Promise.resolve(s))));
  }

  async function retryLocked(): Promise<void> {
    if (!shown.some((s) => s.text === null)) return;
    await keysArrived();
  }

  /** Checks signatures again once the authors' signing keys are known. */
  async function retryUnverified(): Promise<void> {
    if (!shown.some((s) => s.signature === "unverified")) return;
    shown = await Promise.all(shown.map((s) => (s.signature === "unverified" ? open(s.raw) : Promise.resolve(s))));
  }

  // signing keys loaded: recheck signatures
  $effect(() => {
    if (ring.signingKeysLoaded === 0) return;
    untrack(() => {
      retryUnverified().catch((err: unknown) => {
        console.warn("signatures", err);
      });
    });
  });

  /** Fetches signing keys if a signature could not be checked. */
  function loadSigningKeys(): void {
    if (!shown.some((s) => s.signature === "unverified")) return;
    ring.loadSigningKeys().catch((err: unknown) => {
      console.warn("signing keys", err);
    });
  }

  /** Folds new, edited and deleted messages into the view; true if some were new. */
  async function merge(changes: Message[]): Promise<boolean> {
    let appended = false;
    let next = shown;
    for (const m of changes) {
      rev = Math.max(rev, m.rev);
      const at = next.findIndex((s) => s.id === m.id);
      if (m.deleted) {
        deletedIds.add(m.id);
        if (at >= 0) next = next.filter((s) => s.id !== m.id);
      } else if (at >= 0) {
        const d = await open(m);
        next = next.map((s) => (s.id === m.id ? d : s));
      } else if (m.id > (next.at(-1)?.id ?? 0)) {
        next = [...next, await open(m)];
        appended = true;
        if (loaded) arrived.add(m.id);
      }
      // older messages not loaded: ignored
    }
    shown = next;
    return appended;
  }

  /** Folds in what changed since the newest revision shown. */
  async function poll(): Promise<void> {
    const gen = generation;
    const changes = await api.messages(channel.id, { sinceRev: rev });
    if (gen !== generation) return;
    if (noKey) await retryLocked();
    loadSigningKeys();
    const follow = nearBottom();
    if ((await merge(changes)) && follow) await scrollDown();
    markRead();
  }

  /** Polls now, one request at a time; a call during one runs after it. */
  function pollNow(): void {
    if (!loaded) return;
    if (polling) {
      pollAgain = true;
      return;
    }
    polling = true;
    poll()
      .catch((err: unknown) => {
        console.warn("messages", err);
      })
      .finally(() => {
        polling = false;
        if (pollAgain) {
          pollAgain = false;
          pollNow();
        }
      });
  }

  // load on channel change; only channel.id is tracked
  $effect(() => {
    const id = channel.id;
    const gen = ++generation;
    loaded = false;
    arrived.clear();
    shown = [];
    rev = 0;
    markedRead = 0;
    hasOlder = false;
    error = "";
    editing = null;
    replying = null;
    picking = null;
    deletedIds.clear();
    const load = async (): Promise<void> => {
      if (encrypted) {
        await ring.ensure(channel);
        noKey = !ring.current(id);
      }
      const msgs = await api.messages(id);
      const decoded = await Promise.all(msgs.map(open));
      if (gen !== generation) return;
      shown = decoded;
      loadSigningKeys();
      rev = Math.max(0, ...msgs.map((m) => m.rev));
      hasOlder = msgs.length === pageSize;
      loaded = true;
      loadedFor = id;
      await scrollDown();
      if (list) appear(list);
      markRead();
    };
    untrack(() => {
      load().catch((err: unknown) => {
        if (gen === generation) error = errorText(err);
      });
    });
    return () => {
      generation++;
    };
  });

  // polling: fallback without push, safety net with it
  $effect(() => {
    const timer = setInterval(pollNow, events.connected ? pushedPollMs : pollMs);
    return () => {
      clearInterval(timer);
    };
  });

  // pushed changes of this channel; after a reconnect, whatever was missed
  $effect(() =>
    events.on((e) => {
      if (e.type === "hello" || (e.type === "messages" && e.channel_id === channel.id)) {
        pollNow();
      } else if (e.type === "keys" && e.channel_id === channel.id) {
        keysArrived().catch((err: unknown) => {
          console.warn("channel keys", err);
        });
      }
    }),
  );

  async function older(): Promise<void> {
    const first = shown[0]?.id;
    if (!first || !list) return;
    const before = list.scrollHeight;
    const msgs = await api.messages(channel.id, { before: first });
    shown = [...(await Promise.all(msgs.map(open))), ...shown];
    hasOlder = msgs.length === pageSize;
    await tick();
    list.scrollTop += list.scrollHeight - before; // keep the view in place
  }

  // motd card appears or goes: stay at the bottom if there before
  let motdVisible = false;
  $effect.pre(() => {
    const visible = motd.shown && motd.value !== null;
    if (visible === motdVisible) return;
    motdVisible = visible;
    const follow = untrack(() => list !== undefined && nearBottom());
    void tick().then(() => {
      if (follow) void scrollDown();
    });
  });

  // motd follows channel and revision (pushed with the channel list)
  $effect(() => {
    const id = channel.id;
    const motdRev = channel.motd_rev ?? 0;
    const seen = channel.motd_seen_rev ?? 0;
    untrack(() => {
      motd.follow(id);
      motd.load(api, id, encrypted, motdRev, seen).catch((err: unknown) => {
        console.warn("motd", err);
      });
    });
  });

  async function saveMotd(text: string, dismiss: MotdDismiss, tone: MotdTone): Promise<void> {
    await motd.save(api, channel, me.user.id, text, dismiss, tone);
    await scrollDown();
  }

  function startForward(m: Shown): void {
    forwardError = "";
    forwarding = m;
  }

  async function forwardTo(m: Shown, target: Channel): Promise<void> {
    if (m.text === null) return;
    forwardBusy = true;
    forwardError = "";
    try {
      await forwardMessage(api, channel, me.user.id, m, target);
      forwarding = null;
      say(t("text.forwarded", { channel: target.name }));
    } catch (err) {
      forwardError = err instanceof Error && err.message === "no channel key" ? t("text.forwardNoKey") : errorText(err);
    } finally {
      forwardBusy = false;
    }
  }

  /** Text as sent: emoticons as emoji, if wanted. */
  function typed(text: string): string {
    return settings.current.emoticons ? emojify(text) : text;
  }

  async function send(): Promise<void> {
    const text = encodeMentions(typed(draft.text.trim()), members);
    if ((!text && draft.files.length === 0) || sending || draft.uploading) return;
    if (draft.files.some((p) => p.uploaded === null)) {
      error = t("file.removeFailed");
      return;
    }
    sending = true;
    error = "";
    try {
      const replyTo = replying?.id;
      const preview = await draft.previewFor(text);
      const fileIds = draft.files.flatMap((p) => (p.uploaded ? [p.uploaded.id] : []));
      const posted = await withNewestKey(api, channel.id, async () =>
        api.postMessage(channel.id, await messageContent(ring, channel, me.user.id, text, preview, fileIds), replyTo, fileIds),
      );
      draft.clear();
      replying = null;
      await merge([posted]);
      await scrollDown();
      markRead();
    } catch (err) {
      error = errorText(err);
    } finally {
      sending = false;
    }
  }

  async function saveEdit(): Promise<void> {
    const e = editing;
    if (!e) return;
    const text = encodeMentions(typed(e.text.trim()), members);
    const before = shown.find((s) => s.id === e.id);
    if (!text && !before?.files.length) return;
    // preview kept while the first link stays; no new one built
    const old = before?.preview ?? null;
    const preview = firstLink(text) === old?.url ? old : null;
    // file ids re-signed with the new text
    const fileIds = before?.fileIds ?? null;
    try {
      const edited = await withNewestKey(api, channel.id, async () =>
        api.editMessage(channel.id, e.id, await messageContent(ring, channel, me.user.id, text, preview, fileIds)),
      );
      editing = null;
      await merge([edited]);
    } catch (err) {
      error = errorText(err);
    }
  }

  /** Own message re-sealed without its preview: gone for everyone. */
  async function dropPreview(m: Shown): Promise<void> {
    const text = m.text;
    if (text === null || m.author?.id !== me.user.id) return;
    try {
      const edited = await withNewestKey(api, channel.id, async () =>
        api.editMessage(channel.id, m.id, await messageContent(ring, channel, me.user.id, text, null, m.fileIds)),
      );
      await merge([edited]);
    } catch (err) {
      error = errorText(err);
    }
  }

  async function remove(id: number): Promise<void> {
    confirmDelete = null;
    try {
      await api.deleteMessage(channel.id, id);
      deletedIds.add(id);
      shown = shown.filter((s) => s.id !== id);
      if (replying?.id === id) replying = null;
    } catch (err) {
      error = errorText(err);
    }
  }

  function addFiles(files: Iterable<File>): void {
    if (!canAttach) return;
    error = draft.addFiles(api, channel.id, files);
  }

  function onDragOver(e: DragEvent): void {
    if (!canAttach || !e.dataTransfer?.types.includes("Files")) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "copy";
    dragging = true;
  }

  function onDrop(e: DragEvent): void {
    dragging = false;
    if (!canAttach || !e.dataTransfer?.files.length) return;
    e.preventDefault();
    addFiles(e.dataTransfer.files);
    composer?.focus();
  }

  /** Touch: long press opens the action sheet; links keep the system menu. */
  function openSheet(e: MouseEvent, m: Shown): void {
    if (!pointer.touch || editing?.id === m.id) return;
    // Links keep their own menu; the preview card opens the message sheet (hide preview).
    if (e.target instanceof Element && e.target.closest("a:not(.pv-linkpreview)")) return;
    e.preventDefault();
    sheetFor = m;
  }

  function reply(m: Shown): void {
    replying = m;
    picking = null;
    composer?.focus();
  }

  /** Adds the own reaction with this emoji, or takes it back. */
  async function react(m: Shown, emoji: string): Promise<void> {
    picking = null;
    const mine = m.reactions.find((c) => c.emoji === emoji)?.mine ?? null;
    try {
      let reactions: Reaction[];
      if (mine !== null) {
        await api.removeReaction(channel.id, m.id, mine);
        reactions = m.raw.reactions.filter((r) => r.id !== mine);
      } else {
        const added = await withNewestKey(api, channel.id, async () =>
          api.addReaction(channel.id, m.id, await reactionContent(ring, channel, me.user.id, m.id, emoji)),
        );
        reactions = [...m.raw.reactions, added];
      }
      // shown at once; the next poll brings the new revision
      const d = await open({ ...m.raw, reactions });
      shown = shown.map((s) => (s.id === m.id ? { ...d, rev: s.rev } : s));
    } catch (err) {
      error = errorText(err);
    }
  }

  /** Quoted message as it is now: loaded, deleted since, or as sent. */
  function quoted(q: Quote): Quote & { loaded: boolean } {
    const live = shown.find((s) => s.id === q.id);
    if (live) return { id: q.id, author: live.author, deleted: false, text: live.text, loaded: true };
    if (deletedIds.has(q.id)) return { ...q, deleted: true, text: null, loaded: false };
    return { ...q, loaded: false };
  }

  /** Scrolls to a message, loading up to revealPages older pages; says so when gone. */
  async function reveal(id: number): Promise<void> {
    for (let i = 0; i < revealPages && !shown.some((m) => m.id === id) && hasOlder; i++) await older();
    await tick();
    if (shown.some((m) => m.id === id) && !deletedIds.has(id)) {
      jump(id);
    } else {
      say(t("text.originalGone"));
    }
  }

  /** Short note above the composer, 3 s. */
  function say(text: string): void {
    notice = text;
    setTimeout(() => {
      if (notice === text) notice = "";
    }, 3000);
  }

  // message to show once loaded (Main: a forward's link)
  $effect(() => {
    const id = focusMessage;
    if (id === null || loadedFor !== channel.id) return;
    untrack(() => {
      void reveal(id).finally(() => onFocused?.());
    });
  });

  /** Follows a forward's link to its original. */
  function openOriginal(f: ForwardInfo): void {
    if (f.channel_id === undefined || f.message_id === undefined) return;
    if (f.channel_id === channel.id) {
      void reveal(f.message_id);
    } else if (!onOpenMessage?.(f.channel_id, f.message_id)) {
      say(t("text.originalHidden"));
    }
  }

  /** Scrolls to a loaded message and lights it up briefly. */
  function jump(id: number): void {
    const el = list?.querySelector(`[data-id="${String(id)}"]`);
    if (!el) return;
    el.scrollIntoView({ block: "center", behavior: "smooth" });
    flash = id;
    setTimeout(() => {
      if (flash === id) flash = null;
    }, 1600);
  }
</script>

<svelte:window onfocus={markRead} />

<section
  class="text"
  aria-label={channel.name}
  ondragover={onDragOver}
  ondragleave={(e) => {
    if (e.currentTarget === e.target || !e.currentTarget.contains(e.relatedTarget as Node | null)) dragging = false;
  }}
  ondrop={onDrop}
>
  {#if dragging}
    <div class="dropzone" aria-hidden="true">
      <span class="title-md">{t("file.drop", { channel: channel.name })}</span>
      <span class="hint">{fileHint}</span>
    </div>
  {/if}
  <TextChannelHeader
    {channel}
    {encrypted}
    {compact}
    motd={motdButton}
    onMotd={() => {
      if (motdButton === "show") motd.shown = true;
      else motd.editing = true;
    }}
    end={headerEnd}
  />
  {#if !encrypted}
    <p class="notice">{t("text.plain")}</p>
  {/if}

  {#if motd.value && motd.shown}
    <MotdCard
      motd={motd.value}
      meId={me.user.id}
      {members}
      {encrypted}
      canEdit={isAdmin}
      pending={motd.pending}
      onEdit={() => (motd.editing = true)}
      onAck={(r: number) => {
        motd.markSeen(api, channel.id, r);
        motd.shown = false;
      }}
      onHide={() => (motd.shown = false)}
    />
  {/if}
  <div class="messages" bind:this={list}>
    {#if hasOlder}
      <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm older" onclick={older}>{t("text.older")}</button>
    {/if}
    {#if shown.length === 0 && !error}
      <p class="empty">{t("text.empty")}</p>
    {/if}
    {#each shown as m, i (m.id)}
      {#if newDay(shown, i)}
        <div class="day" role="separator"><span>{dayLabel(m.at, day)}</span></div>
      {/if}
      <MessageRow
        {api}
        channelId={channel.id}
        {m}
        meId={me.user.id}
        {members}
        follow={grouped(shown, i)}
        quote={m.quote ? quoted(m.quote) : null}
        {time}
        bot={m.author ? bots.has(m.author.id) : false}
        userTitle={m.author ? titles.get(m.author.id) : undefined}
        {encrypted}
        {canSend}
        {canReact}
        {canModerate}
        canForward={!me.user.pending}
        flash={flash === m.id}
        arrived={arrived.has(m.id)}
        {openAuthor}
        bind:editing
        bind:picking
        bind:confirmDelete
        {onAuthor}
        onContextMenu={(e: MouseEvent) => {
          openSheet(e, m);
        }}
        onReact={(e: string) => void react(m, e)}
        onReply={() => {
          reply(m);
        }}
        onForward={() => {
          startForward(m);
        }}
        onRemove={() => void remove(m.id)}
        onSaveEdit={() => void saveEdit()}
        onDropPreview={() => void dropPreview(m)}
        onJump={jump}
        onOpenOriginal={openOriginal}
      />
    {/each}
  </div>

  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if notice}<p class="sent" role="status">{notice}</p>{/if}
  {#if motd.editing}
    <MotdDialog
      channelName={channel.name}
      initial={motd.value?.text ?? ""}
      exists={motd.value !== null}
      initialDismiss={motd.value?.dismiss ?? "auto"}
      initialTone={motd.value?.tone ?? "brass"}
      onSave={saveMotd}
      onClear={() => motd.clear(api, channel.id)}
      onClose={() => (motd.editing = false)}
    />
  {/if}
  {#if sheetFor}
    {@const m = sheetFor}
    <MessageSheet
      {m}
      server={api.server}
      meId={me.user.id}
      {members}
      {canSend}
      {canReact}
      {canModerate}
      canForward={!me.user.pending}
      onReply={() => {
        reply(m);
      }}
      onForward={() => {
        startForward(m);
      }}
      onEdit={(text: string) => (editing = { id: m.id, text })}
      onDropPreview={() => void dropPreview(m)}
      onDelete={() => (deleteAsk = m)}
      onReact={(e: string) => void react(m, e)}
      onCopied={() => {
        say(t("text.copied"));
      }}
      onSelectText={(text: string) => (selecting = text)}
      onClose={() => (sheetFor = null)}
    />
  {/if}
  {#if selecting !== null}
    <BottomSheet title={t("text.selectText")} onClose={() => (selecting = null)}>
      <p class="selectable">{selecting}</p>
    </BottomSheet>
  {/if}
  {#if deleteAsk}
    {@const m = deleteAsk}
    <Modal title={t("text.deleteConfirm")} onClose={() => (deleteAsk = null)}>
      <p class="hint">{t("text.deleteHint")}</p>
      {#snippet actions()}
        <button type="button" class="pv-btn pv-btn--ghost" onclick={() => (deleteAsk = null)}>{t("common.cancel")}</button>
        <button
          type="button"
          class="pv-btn pv-btn--danger"
          onclick={() => {
            void remove(m.id);
            deleteAsk = null;
          }}>{t("text.delete")}</button
        >
      {/snippet}
    </Modal>
  {/if}
  {#if forwarding}
    {@const m = forwarding}
    <ForwardDialog
      targets={forwardTargets.filter((c) => c.id !== channel.id)}
      busy={forwardBusy}
      error={forwardError}
      onPick={(c: Channel) => void forwardTo(m, c)}
      onClose={() => (forwarding = null)}
    />
  {/if}

  {#if aboveComposer}{@render aboveComposer()}{/if}
  {#if !canSend}
    <p class="notice">{t("text.readOnly")}</p>
  {:else if encrypted && noKey}
    <p class="notice">{t("text.noKeyYet")}</p>
  {:else}
    <Composer
      bind:this={composer}
      {draft}
      meId={me.user.id}
      {members}
      channelName={channel.name}
      {canAttach}
      {sending}
      bind:replying
      onError={(e: string) => (error = e)}
      onSend={() => void send()}
      onFiles={addFiles}
    />
  {/if}
</section>

<style>
  .selectable {
    margin: 0 var(--space-3) var(--space-3);
    font: var(--pv-ts-body) var(--pv-sans);
    color: var(--fg);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    -webkit-user-select: text;
    user-select: text;
    -webkit-touch-callout: default;
  }

  .text {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  /* files dragged over the channel */
  .dropzone {
    position: absolute;
    inset: 0;
    z-index: 5;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: var(--space-2);
    border: 2px dashed var(--brass);
    border-radius: var(--pv-radius-lg);
    background: var(--bg-200);
    pointer-events: none;
  }

  .notice {
    margin: 0;
    padding: var(--space-2) var(--space-3);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    background: var(--bg-300);
    font: 400 var(--pv-ts-label) var(--pv-sans);
  }

  /* timeline scrolls; composer stays at the bottom */
  .messages {
    flex: 1;
    min-height: 0;
    overflow: auto;
    display: flex;
    flex-direction: column;
    margin: 0 calc(-1 * var(--main-bleed, var(--space-4)));
    padding: var(--space-3) 0 var(--space-2);
  }

  .older {
    align-self: center;
    margin: var(--space-2) 0;
  }

  .empty {
    margin: auto;
    color: var(--fg-muted);
  }

  /* day separator: hairlines beside the date */
  .day {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    margin: var(--space-2) var(--space-4) var(--space-1);
    font: var(--pv-fw-bold) var(--pv-ts-overline) var(--pv-sans);
    letter-spacing: var(--pv-overline-track);
    text-transform: var(--pv-overline-case);
    color: var(--fg-muted);
  }

  .day::before,
  .day::after {
    content: "";
    flex: 1;
    height: 1px;
    background: var(--line);
  }

  .sent {
    margin: 0;
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }
</style>
