<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { tick, untrack } from "svelte";

  import { type FileChoice, fileChoices, formatSize, maxFileBytes, maxFiles } from "../lib/attachments";
  import { composer as composerStore } from "../lib/composer.svelte";
  import type { Draft } from "../lib/draft.svelte";
  import { percent } from "../lib/format";
  import { i18n, t } from "../lib/i18n.svelte";
  import type { Mentionable } from "../lib/markup";
  import type { MenuItem } from "../lib/menu";
  import { pointer } from "../lib/pointer.svelte";
  import { quoteText, type Shown } from "../lib/timeline";
  import ComposerBox from "./ComposerBox.svelte";
  import EmojiPanel from "./EmojiPanel.svelte";
  import LinkCard from "./LinkCard.svelte";
  import Avatar from "./ui/Avatar.svelte";
  import ContextMenu from "./ui/ContextMenu.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";
  import MenuSheet from "./ui/MenuSheet.svelte";

  interface Props {
    draft: Draft;
    meId: number;
    members: Mentionable[];
    channelName: string;
    canAttach: boolean;
    sending: boolean;
    replying?: Shown | null;
    onSend: () => void;
    onFiles: (files: Iterable<File>) => void;
    /** Error to show; "" clears it. */
    onError: (error: string) => void;
  }

  let {
    draft,
    meId,
    members,
    channelName,
    canAttach,
    sending,
    replying = $bindable(null),
    onSend,
    onFiles,
    onError,
  }: Props = $props();

  let textarea = $state<HTMLTextAreaElement>();
  /** Touch: emoji come from the keyboard, no own picker. */
  const ownEmojiPicker = $derived(!pointer.touch);
  let emojiOpen = $state(false);
  /** "+" menu position. */
  let attachMenu = $state<{ x: number; y: number } | null>(null);
  let attachButton = $state<HTMLElement>();
  let fileInput = $state<HTMLInputElement>();
  /** File input's kind (web, Android). */
  let fileKind = $state<FileChoice>("image");

  export function focus(): void {
    textarea?.focus();
  }

  // insert requests from elsewhere in the window ("Erwähnen")
  $effect(() => {
    const req = composerStore.insert;
    if (!req) return;
    untrack(() => {
      draft.text = draft.text.trim() ? `${draft.text.trimEnd()} ${req.text}` : req.text;
      composerStore.insert = null;
      void tick().then(() => {
        textarea?.focus();
        const end = textarea?.value.length ?? 0;
        textarea?.setSelectionRange(end, end);
      });
    });
  });

  /** File picker: desktop system dialog (last folder), else the file input. */
  async function pickFiles(kind: FileChoice): Promise<void> {
    const choice = fileChoices[kind];
    if (!window.palaver.pickFiles) {
      fileKind = kind;
      await tick();
      fileInput?.click();
      return;
    }
    const picked = await window.palaver.pickFiles(
      { name: t(choice.filter), extensions: [...choice.extensions], all: t("file.filterAll") },
      maxFileBytes,
    );
    if (!picked) return;
    const files: File[] = [];
    for (const p of picked) {
      if (p.data === null) {
        onError(t("error.attachment_too_large", { fileMb: maxFileBytes / 1024 / 1024 }));
        continue;
      }
      files.push(new File([p.data as BlobPart], p.name, { type: p.type }));
    }
    onFiles(files);
    textarea?.focus();
  }

  function openAttachMenu(): void {
    if (attachMenu) {
      attachMenu = null;
      return;
    }
    const r = attachButton?.getBoundingClientRect();
    if (r) attachMenu = { x: r.left, y: r.top - 4 };
  }

  const attachItems = $derived<MenuItem[]>([
    ...(["image", "video", "text"] as const).map((kind) => ({
      label: t(fileChoices[kind].label),
      hint: t(fileChoices[kind].hint, { mb: maxFileBytes / 1024 / 1024 }),
      onSelect: () => void pickFiles(kind),
    })),
    { note: t("file.menuNote", { max: maxFiles }) },
  ]);

  /** Inserts at the caret; the panel stays open. */
  function insertEmoji(emoji: string): void {
    const el = textarea;
    const start = el?.selectionStart ?? draft.text.length;
    const end = el?.selectionEnd ?? draft.text.length;
    draft.text = draft.text.slice(0, start) + emoji + draft.text.slice(end);
    const at = start + emoji.length;
    void tick().then(() => {
      el?.setSelectionRange(at, at);
    });
  }

  function removeFile(key: number): void {
    if (draft.removeFile(key)) onError("");
  }

  function onPaste(e: ClipboardEvent): void {
    const pasted = e.clipboardData?.files;
    if (!canAttach || !pasted || pasted.length === 0) return;
    e.preventDefault();
    onFiles(pasted);
  }

  // mention suggestions: "@" plus the start of a name, at the start or after a space
  let suggest = $state<{ start: number; end: number; query: string; index: number } | null>(null);
  const suggestions = $derived.by(() => {
    const s = suggest;
    if (!s) return [];
    const q = s.query.toLowerCase();
    return members
      .filter((m) => m.id !== meId && m.display_name.toLowerCase().startsWith(q))
      .sort((a, b) => a.display_name.localeCompare(b.display_name))
      .slice(0, 6);
  });

  function updateSuggest(): void {
    const el = textarea;
    if (!el || el.selectionStart !== el.selectionEnd) {
      suggest = null;
      return;
    }
    const end = el.selectionStart;
    const found = /(?:^|\s)@([^\n@]{0,32})$/u.exec(draft.text.slice(0, end));
    if (!found) {
      suggest = null;
      return;
    }
    const query = found[1] ?? "";
    const start = end - query.length - 1;
    suggest = { start, end, query, index: suggest?.start === start ? suggest.index : 0 };
  }

  function pickSuggestion(m: Mentionable): void {
    const s = suggest;
    if (!s) return;
    const insert = `@${m.display_name} `;
    draft.text = draft.text.slice(0, s.start) + insert + draft.text.slice(s.end);
    suggest = null;
    const at = s.start + insert.length;
    void tick().then(() => {
      textarea?.focus();
      textarea?.setSelectionRange(at, at);
    });
  }

  /** Keys for the suggestion list; true if taken. */
  function suggestKey(e: KeyboardEvent): boolean {
    const s = suggest;
    const list = suggestions;
    if (!s || list.length === 0) return false;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : list.length - 1;
      suggest = { ...s, index: (s.index + step) % list.length };
      return true;
    }
    if ((e.key === "Enter" || e.key === "Tab") && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      const m = list[s.index] ?? list[0];
      if (m) pickSuggestion(m);
      return true;
    }
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      suggest = null;
      return true;
    }
    return false;
  }

  /** Touch: Enter makes a new line, the button sends (#18). */
  function onKey(e: KeyboardEvent): void {
    if (suggestKey(e)) return;
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing && !pointer.touch) {
      e.preventDefault();
      onSend();
    } else if (e.key === "Escape" && replying) {
      e.preventDefault();
      e.stopPropagation();
      replying = null;
    }
  }
</script>

{#if replying}
  <div class="replying">
    <span class="replying-to">
      {t("text.replyingTo", { name: replying.author?.display_name ?? t("text.deleted") })}
    </span>
    <span class="quote-text">{quoteText({ ...replying, deleted: false }, members, meId)}</span>
    <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={() => (replying = null)}>
      {t("text.cancelReply")}
    </button>
  </div>
{/if}
{#if draft.preview && (draft.preview.loading || draft.preview.preview)}
  {#if draft.preview.preview}
    <LinkCard
      preview={draft.preview.preview}
      compact
      onRemove={() => {
        draft.removePreview();
      }}
    />
  {:else}
    <div class="draft-preview">
      <span class="hint">{t("text.previewLoading")}</span>
      <button
        type="button"
        class="pv-btn pv-btn--ghost pv-btn--sm"
        onclick={() => {
          draft.removePreview();
        }}
      >
        {t("text.previewRemove")}
      </button>
    </div>
  {/if}
{/if}
{#if suggest && suggestions.length > 0}
  <ul class="suggest" role="listbox" aria-label={t("text.mentionSuggestions")}>
    {#each suggestions as m, i (m.id)}
      <li role="option" aria-selected={i === suggest.index}>
        <button
          type="button"
          tabindex="-1"
          class={["pv-channel", i === suggest.index && "pv-channel--active"]}
          onmousedown={(e) => {
            e.preventDefault(); // focus stays in the composer
            pickSuggestion(m);
          }}
        >
          <Avatar name={m.display_name} size="sm" />
          <span class="pv-channel__name">{m.display_name}</span>
        </button>
      </li>
    {/each}
  </ul>
{/if}
{#if draft.files.length > 0}
  <ul class="pending" aria-label={t("file.pending")}>
    {#each draft.files as p (p.key)}
      <li class={["file", p.error && "failed", !p.error && p.noPicture && "warning"]}>
        <Icon name={p.kind === "video" ? "play" : "file"} size={16} />
        <span class="name" title={p.name}>{p.name}</span>
        <span class="size">
          {p.error ||
            (p.uploaded
              ? p.noPicture
                ? t("file.noPictureUpload")
                : formatSize(p.size, i18n.locale)
              : percent(p.progress * 100))}
        </span>
        {#if !p.uploaded && !p.error}
          {@const pct = Math.round(p.progress * 100)}
          <div
            class="pv-progress"
            role="progressbar"
            aria-label={t("file.uploading", { name: p.name })}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={pct}
            aria-valuetext={percent(pct)}
          >
            <div class="pv-progress__fill" style:width={`${String(pct)}%`}></div>
          </div>
        {/if}
        <IconButton
          icon="x"
          size="sm"
          label={t("file.remove", { name: p.name })}
          onclick={() => {
            removeFile(p.key);
          }}
        />
      </li>
    {/each}
  </ul>
{/if}
<ComposerBox
  bind:value={draft.text}
  bind:textarea
  {members}
  tools={canAttach || ownEmojiPicker}
  placeholder={t("text.placeholder")}
  label={t("text.composerLabel", { channel: channelName })}
  oninput={updateSuggest}
  onclick={updateSuggest}
  onblur={() => (suggest = null)}
  onkeydown={onKey}
  onpaste={onPaste}
>
  {#snippet start()}
    {#if canAttach}
      <span class="tool" bind:this={attachButton}>
        <IconButton
          icon="plus"
          size="sm"
          class="attach-button"
          label={t("file.attach")}
          pressed={attachMenu !== null}
          disabled={draft.files.length >= maxFiles}
          onclick={openAttachMenu}
        />
      </span>
      <input
        type="file"
        multiple
        accept={fileChoices[fileKind].accept}
        hidden
        bind:this={fileInput}
        onchange={(e) => {
          const input = e.currentTarget;
          if (input.files) onFiles(input.files);
          input.value = "";
        }}
      />
    {/if}
    {#if ownEmojiPicker}
      <IconButton
        icon="smile"
        size="sm"
        label={t("emoji.title")}
        pressed={emojiOpen}
        onclick={() => (emojiOpen = !emojiOpen)}
      />
      {#if emojiOpen}
        <EmojiPanel onPick={insertEmoji} onClose={() => (emojiOpen = false)} />
      {/if}
    {/if}
  {/snippet}
  {#snippet end()}
    <IconButton
      icon="send"
      size="sm"
      class="pv-composer__send"
      label={t("text.send")}
      disabled={(!draft.text.trim() && draft.files.length === 0) || sending || draft.uploading}
      onclick={onSend}
    />
  {/snippet}
</ComposerBox>
{#if attachMenu && pointer.touch}
  <MenuSheet label={t("file.attach")} items={attachItems} onClose={() => (attachMenu = null)} />
{:else if attachMenu}
  <ContextMenu
    x={attachMenu.x}
    y={attachMenu.y}
    above
    label={t("file.attach")}
    items={attachItems}
    onClose={() => (attachMenu = null)}
  />
{/if}

<style>
  .pending {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .file {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: 2px var(--space-1) 2px var(--space-3);
    border-radius: var(--pv-radius-md);
    background: var(--bg-300);
    color: var(--fg-muted);
    font: 400 var(--pv-ts-label) var(--pv-sans);
  }

  .file .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg);
  }

  .file .size {
    white-space: nowrap;
  }

  .file.failed .size {
    color: var(--live);
    white-space: normal;
  }

  .file.warning .size {
    color: var(--brass-text);
    white-space: normal;
  }

  .file .pv-progress {
    flex: none;
    width: 80px;
  }

  .suggest {
    list-style: none;
    margin: 0 0 var(--space-1);
    padding: var(--space-1);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    background: var(--bg-100);
    box-shadow: var(--shadow-pop);
  }

  .draft-preview {
    display: flex;
    align-items: flex-end;
    gap: var(--space-2);
  }

  .replying {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: 0 0 0 var(--space-3);
    border-left: 2px solid var(--brass);
    font: 400 var(--pv-ts-label) var(--pv-sans);
    color: var(--fg-muted);
  }

  .replying-to {
    flex: none;
    font-weight: 600;
    color: var(--fg);
  }

  .replying .quote-text {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
