<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api, Member } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { i18n, t } from "../lib/i18n.svelte";
  import { clock } from "../lib/minutes";
  import type { MinutesSession } from "../lib/minutes-session.svelte";
  import type { MinutesSync } from "../lib/minutes-sync.svelte";
  import { pointer } from "../lib/pointer.svelte";
  import { settings } from "../lib/settings.svelte";
  import FormatToolbar from "./ui/FormatToolbar.svelte";
  import MinutesPanel from "./ui/MinutesPanel.svelte";
  import type { MinutesExport } from "../lib/minutes-export";

  // The running minutes on the stage: panel, toolbar, editor.

  interface Props {
    api: Api;
    members: Member[];
    session: MinutesSession;
    /** The running minutes (session.current). */
    sync: MinutesSync;
    phone: boolean;
  }

  let { api, members, session, sync, phone }: Props = $props();

  const dock = $derived(pointer.touch && phone ? "bottom" : "top");
</script>

<!-- Formatted view, or Markdown keys on touch screens. -->
{#snippet tools()}
  {#if settings.current.minutesView === "rich"}
    <FormatToolbar control={session.control} {dock} disabled={sync.status === "loading"} />
  {:else if pointer.touch}
    <div class="pv-mdkeys" role="toolbar" aria-label={t("fmt.markdownKeys")}>
      {#each [["#", "# ", "fmt.h1"], ["-", "- ", "fmt.bullets"], ["[ ]", "- [ ] ", "fmt.tasks"], ["**", "**", "fmt.bold"]] as const as [glyph, typed, label] (glyph)}
        <button
          type="button"
          class="pv-btn pv-btn--ghost pv-btn--sm"
          aria-label={t(label)}
          onmousedown={(e) => {
            e.preventDefault();
          }}
          onclick={() => {
            session.control.insert(typed);
          }}>{glyph}</button
        >
      {/each}
    </div>
  {/if}
{/snippet}

<MinutesPanel
  title={t("minutes.title")}
  caption={t("minutes.caption", {
    time: clock(new Date(sync.info.started_at), i18n.locale),
    name: sync.info.started_by?.display_name ?? t("minutes.someone"),
  })}
  writers={sync.writers.map((w) => ({
    name: w.name,
    avatar: avatars.url(api, w.id, members.find((m) => m.id === w.id)?.avatar_version ?? null),
    peer: w.peer,
    self: w.self,
  }))}
  status={sync.behind ? "syncing" : sync.status === "loading" ? "loading" : "synced"}
  compact={phone}
  onExport={(kind: MinutesExport) => {
    session.exportAs(kind);
  }}
  canPost={session.canPost()}
  onEnd={session.mayEnd(sync) ? () => (session.endAsk = true) : undefined}
  toolbar={sync.canWrite ? tools : undefined}
  toolbarDock={dock}
>
  {#if sync.problem === "no_key"}
    <p class="minutes-note">{t("minutes.noKey")}</p>
  {:else if sync.problem === "full"}
    <p class="minutes-note">{t("minutes.full")}</p>
  {/if}
  {#if sync.status === "loading"}
    <div class="pv-minutes__loading" aria-hidden="true">
      <span class="pv-skeleton pv-skeleton--title" style:width="45%"></span>
      <div class="pv-skeleton-lines">
        <span class="pv-skeleton pv-skeleton--text" style:width="70%"></span>
        <span class="pv-skeleton pv-skeleton--text" style:width="55%"></span>
        <span class="pv-skeleton pv-skeleton--text" style:width="62%"></span>
      </div>
    </div>
  {:else}
    <!-- Editor chunk (CodeMirror, Yjs) loads with the first minutes. -->
    {#await import("./ui/MarkdownDoc.svelte") then { default: MarkdownDoc }}
      {#key sync}
        <MarkdownDoc
          text={sync.text}
          awareness={sync.awareness}
          readonly={!sync.canWrite}
          mode={settings.current.minutesView}
          label={t("minutes.title")}
          placeholder={t(settings.current.minutesView === "source" ? "minutes.placeholderSource" : "minutes.placeholder")}
          control={session.control}
        />
      {/key}
    {/await}
  {/if}
</MinutesPanel>

<style>
  .minutes-note {
    margin: 0 0 var(--space-2);
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }
</style>
