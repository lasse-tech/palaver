<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import type { ForwardInfo } from "../lib/content";
  import { dateTime } from "../lib/format";
  import { hidePreview, previewHidden } from "../lib/hidden-previews.svelte";
  import { t } from "../lib/i18n.svelte";
  import { decodeMentions, type Mentionable, parse } from "../lib/markup";
  import { pointer } from "../lib/pointer.svelte";
  import { settings } from "../lib/settings.svelte";
  import { callNote } from "../lib/direct-calls.svelte";
  import { type Quote, quoteText, type Shown, signatureHint, signatureLabel } from "../lib/timeline";
  import Attachments from "./Attachments.svelte";
  import ComposerBox from "./ComposerBox.svelte";
  import EmojiPanel from "./EmojiPanel.svelte";
  import LinkCard from "./LinkCard.svelte";
  import MessageText from "./MessageText.svelte";
  import Reactions from "./Reactions.svelte";
  import Avatar from "./ui/Avatar.svelte";
  import BotBadge from "./ui/BotBadge.svelte";
  import UserTitle from "./ui/UserTitle.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";

  interface Props {
    api: Api;
    channelId: number;
    m: Shown;
    meId: number;
    members: Mentionable[];
    /** Follow-up of the message before. */
    follow: boolean;
    /** Quoted message as it is now; loaded: in the timeline. */
    quote: (Quote & { loaded: boolean }) | null;
    time: Intl.DateTimeFormat;
    bot: boolean;
    /** Author's title; missing: none. */
    userTitle?: string | undefined;
    encrypted: boolean;
    canSend: boolean;
    canReact: boolean;
    canModerate: boolean;
    canForward: boolean;
    flash: boolean;
    arrived: boolean;
    openAuthor: string | null;
    editing?: { id: number; text: string } | null;
    /** Message whose emoji panel is open. */
    picking?: number | null;
    /** Message whose deletion awaits confirmation. */
    confirmDelete?: number | null;
    onAuthor?: ((authorId: number, anchor: HTMLElement, messageId: number) => void) | undefined;
    onContextMenu: (e: MouseEvent) => void;
    onReact: (emoji: string) => void;
    onReply: () => void;
    onForward: () => void;
    onRemove: () => void;
    onSaveEdit: () => void;
    /** Own message: re-sealed without its preview. */
    onDropPreview: () => void;
    onJump: (id: number) => void;
    onOpenOriginal: (f: ForwardInfo) => void;
  }

  let {
    api,
    channelId,
    m,
    meId,
    members,
    follow,
    quote,
    time,
    bot,
    userTitle,
    encrypted,
    canSend,
    canReact,
    canModerate,
    canForward,
    flash,
    arrived,
    openAuthor,
    editing = $bindable(null),
    picking = $bindable(null),
    confirmDelete = $bindable(null),
    onAuthor,
    onContextMenu,
    onReact,
    onReply,
    onForward,
    onRemove,
    onSaveEdit,
    onDropPreview,
    onJump,
    onOpenOriginal,
  }: Props = $props();

  const parsed = $derived(m.text === null ? null : parse(m.text, members, meId));
  const own = $derived(m.author?.id === meId);
  const previewOff = $derived(!!m.preview && previewHidden(api.server, m.id));

  let pickerAnchor = $state<HTMLElement>();
  /** Reaction button position; the emoji panel opens there. */
  let pickAnchor = $state<DOMRect>();

  function onEditKey(e: KeyboardEvent): void {
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing && !pointer.touch) {
      e.preventDefault();
      onSaveEdit();
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      editing = null;
    }
  }
</script>

<!-- tabindex -1: a tap focuses the message and shows its actions (touch) -->
<article
  data-id={m.id}
  tabindex="-1"
  oncontextmenu={onContextMenu}
  class={[
    "pv-msg",
    "message",
    settings.current.messageDensity === "compact" && "compact",
    follow && "pv-msg--grouped",
    (parsed?.mentionsMe === true || quote?.author?.id === meId) && !own && "pv-msg--mention",
    flash && "flash",
    arrived && "arrived",
  ]}
>
  {#if follow}
    <time class="side-time" datetime={m.at.toISOString()} title={dateTime(m.at)}>{time.format(m.at)}</time>
  {:else}
    <Avatar
      name={m.author?.display_name ?? "?"}
      src={m.author ? avatars.url(api, m.author.id, m.author.avatar_version) : undefined}
      size="md"
    />
  {/if}
  <div class="content">
    {#if quote}
      <button
        type="button"
        class="quote"
        disabled={!quote.loaded}
        title={quote.loaded ? t("text.jumpTo") : undefined}
        onclick={() => {
          onJump(quote.id);
        }}
      >
        <span class="quote-author">{quote.author?.display_name ?? t("text.deleted")}</span>
        <span class={["quote-text", (quote.deleted || quote.text === null) && "gone"]}
          >{quoteText(quote, members, meId)}</span
        >
      </button>
    {/if}
    {#if !follow}
      {@const author = m.author ? members.find((x) => x.id === m.author?.id) : undefined}
      <div class="pv-msg__head">
        {#if author && onAuthor}
          {@const open = openAuthor === `chat:${String(m.id)}`}
          <button
            type="button"
            class={["pv-msg__author", "pv-msg__authorbtn", open && "pv-msg__authorbtn--open"]}
            aria-haspopup="dialog"
            aria-expanded={open}
            onclick={(e) => {
              onAuthor(author.id, e.currentTarget, m.id);
            }}
          >
            {m.author?.display_name}
          </button>
        {:else}
          <span class="pv-msg__author">{m.author?.display_name ?? t("text.deleted")}</span>
        {/if}
        {#if bot}<BotBadge />{/if}
        {#if userTitle}<UserTitle title={userTitle} />{/if}
        <time class="pv-msg__time" datetime={m.at.toISOString()} title={dateTime(m.at)}>{time.format(m.at)}</time>
      </div>
    {/if}
    {#if m.forward}
      {@const f = m.forward}
      {#if f.channel_id !== undefined && f.message_id !== undefined}
        <button
          type="button"
          class="forwarded link"
          title={t("text.openOriginal")}
          onclick={() => {
            onOpenOriginal(f);
          }}
        >
          <Icon name="forward" size={14} />
          {t("text.forwardedFrom", { author: f.author, channel: f.channel })}
        </button>
      {:else}
        <p class="forwarded">
          <Icon name="forward" size={14} />
          {t("text.forwardedFrom", { author: f.author, channel: f.channel })}
        </p>
      {/if}
    {/if}
    {#if editing?.id === m.id}
      <ComposerBox
        class="edit"
        bind:value={editing.text}
        {members}
        label={t("text.edit")}
        onkeydown={onEditKey}
        autofocus
      />
      {#if pointer.touch}
        <div class="edit-buttons">
          <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={() => (editing = null)}>
            {t("common.cancel")}
          </button>
          <button type="button" class="pv-btn pv-btn--primary pv-btn--sm" onclick={onSaveEdit}>
            {t("text.save")}
          </button>
        </div>
      {:else}
        <span class="hint">{t("text.editHint")}</span>
      {/if}
    {:else if parsed}
      <div class="pv-msg__body">
        {#if m.text !== null && callNote(m.text)}
          {@const note = callNote(m.text)}
          <span class="call-note"><Icon name="phone" size={16} />{note ? t(note) : ""}</span>
        {:else if m.text}<MessageText blocks={parsed.blocks} />{/if}
        {#if m.editedAt}
          <span class="edited" title={t("text.editedAt", { at: dateTime(m.editedAt) })}>{t("text.edited")}</span>
        {/if}
        {#if encrypted && m.signature !== "valid"}
          <span class={["signature", m.signature === "invalid" && "bad"]} title={t(signatureHint[m.signature])}>
            {t(signatureLabel[m.signature])}
          </span>
        {/if}
      </div>
    {:else}
      <div class="pv-msg__body locked"><Icon name="lock" size={14} /> {t("text.locked")}</div>
    {/if}
    {#if m.preview && !previewOff && editing?.id !== m.id}
      <LinkCard
        preview={m.preview}
        own={own && m.text !== null}
        onHide={() => {
          if (own && m.text !== null) onDropPreview();
          else hidePreview(api.server, m.id, true);
        }}
      />
    {/if}
    {#if m.files.length > 0}
      <Attachments {api} {channelId} files={m.files} />
    {/if}
    {#if m.reactions.length > 0}
      <Reactions reactions={m.reactions} {members} disabled={!canReact} {onReact} />
    {/if}
  </div>
  {#if (canSend || own || canModerate || previewOff) && editing?.id !== m.id && !pointer.touch}
    <div class="actions" role="toolbar" aria-label={t("text.actions")}>
      {#if confirmDelete === m.id}
        <span class="question">{t("text.deleteConfirm")}</span>
        <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={() => (confirmDelete = null)}>
          {t("common.cancel")}
        </button>
        <button type="button" class="pv-btn pv-btn--danger pv-btn--sm" onclick={onRemove}>
          {t("text.delete")}
        </button>
      {:else}
        {#if canReact}
          <span class="picker-anchor" bind:this={pickerAnchor}>
            <IconButton
              icon="smile-plus"
              size="sm"
              label={t("text.react")}
              pressed={picking === m.id}
              onclick={() => {
                pickAnchor = pickerAnchor?.getBoundingClientRect();
                picking = picking === m.id ? null : m.id;
              }}
            />
            {#if picking === m.id}
              <EmojiPanel anchor={pickAnchor} onPick={onReact} onClose={() => (picking = null)} />
            {/if}
          </span>
        {/if}
        {#if canSend}
          <IconButton icon="reply" size="sm" label={t("text.reply")} onclick={onReply} />
        {/if}
        {#if canForward && m.text !== null}
          <IconButton icon="forward" size="sm" label={t("text.forward")} onclick={onForward} />
        {/if}
        {#if previewOff}
          <IconButton
            icon="eye"
            size="sm"
            label={t("text.previewShow")}
            onclick={() => {
              hidePreview(api.server, m.id, false);
            }}
          />
        {/if}
        {#if own && m.text !== null}
          <IconButton
            icon="pencil"
            size="sm"
            label={t("text.edit")}
            onclick={() => (editing = { id: m.id, text: decodeMentions(m.text ?? "", members, null) })}
          />
        {/if}
        {#if own || canModerate}
          <IconButton
            icon="trash"
            size="sm"
            class="destructive"
            label={t("text.delete")}
            onclick={() => (confirmDelete = m.id)}
          />
        {/if}
      {/if}
    </div>
  {/if}
</article>

<style>
  /* 1:1 call that nobody answered */
  .call-note {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    color: var(--fg-muted);
  }

  .message {
    position: relative;
    outline: none;
  }

  /* "Kompakt" density: 3px instead of the design system's 6px */
  .message.pv-msg.compact {
    padding-top: 3px;
    padding-bottom: 3px;
  }

  .message.pv-msg--grouped.compact {
    padding-top: 0;
    padding-bottom: 0;
  }

  .message:focus-within {
    background: var(--bg-300);
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .message:hover {
      background: var(--bg-300);
    }

    .message:hover .side-time {
      visibility: visible;
    }

    .message:hover .actions {
      display: flex;
    }
  }

  /* time beside grouped follow-ups, on hover only */
  .side-time {
    align-self: start;
    padding-top: 3px;
    text-align: right;
    font: 500 11px/16px var(--pv-mono);
    color: var(--fg-subtle);
    visibility: hidden;
  }

  .message:focus-within .side-time {
    visibility: visible;
  }

  .content {
    min-width: 0;
  }

  /* keep line breaks */
  .pv-msg__body {
    white-space: pre-wrap;
  }

  .edited {
    margin-left: var(--space-1);
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }

  .signature {
    margin-left: var(--space-1);
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-subtle);
  }

  .signature.bad {
    font-weight: 600;
    color: var(--live);
  }

  .locked {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    color: var(--fg-muted);
    font-style: italic;
  }

  /* floats over the top right corner on hover and focus */
  .actions {
    position: absolute;
    top: -12px;
    right: var(--space-4);
    display: none;
    align-items: center;
    gap: 2px;
    padding: 2px;
    background: var(--bg-100);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    box-shadow: var(--shadow-pop);
    z-index: 1;
  }

  .message:focus-within .actions,
  .actions:has(.question),
  .actions:has(:global(.panel)) {
    display: flex;
  }

  /* touch: below the message, wrapping */
  @media (hover: none) and (pointer: coarse) {
    .actions {
      position: static;
      grid-column: 2;
      flex-wrap: wrap;
      justify-self: start;
      margin-top: var(--space-1);
      box-shadow: none;
    }
  }

  .actions :global(.destructive) {
    color: var(--live);
  }

  .forwarded {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    margin: 0;
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    font-style: italic;
    color: var(--fg-muted);
  }

  /* with the original's ids: a link */
  .forwarded.link {
    padding: 0;
    border: 0;
    background: none;
    text-align: left;
    cursor: pointer;
  }

  .forwarded.link:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .forwarded.link:hover {
      color: var(--brass-text);
      text-decoration: underline;
    }
  }

  .picker-anchor {
    position: relative;
  }

  /* reply quote: one line above the head */
  .quote {
    display: flex;
    align-items: baseline;
    gap: var(--space-2);
    max-width: 100%;
    margin: 0 0 2px;
    padding: 0 0 0 var(--space-2);
    border: 0;
    border-left: 2px solid var(--line-strong);
    background: transparent;
    color: var(--fg-muted);
    font: 400 var(--pv-ts-label) var(--pv-sans);
    text-align: left;
    cursor: pointer;
  }

  .quote:disabled {
    cursor: default;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .quote:not(:disabled):hover {
      color: var(--fg);
    }
  }

  .quote:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  .quote-author {
    flex: none;
    font-weight: 600;
  }

  .quote-text {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .gone {
    font-style: italic;
  }

  /* jumped to */
  .flash {
    background: var(--brass-tint);
  }

  .question {
    padding: 0 var(--space-2);
    font: 500 var(--pv-ts-caption) var(--pv-sans);
    color: var(--live);
  }

  .content :global(.edit) {
    margin-top: var(--space-1);
  }

  .edit-buttons {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
    margin-top: var(--space-1);
  }
</style>
