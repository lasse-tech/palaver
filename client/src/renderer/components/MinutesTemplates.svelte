<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  // Minutes templates of a voice channel (#120): list and editor; changes saved at once.
  import type { Api, Channel } from "../lib/api";
  import type { EventStream } from "../lib/events.svelte";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import { type ChannelTemplate, loadTemplates, maxTemplates, saveTemplate } from "../lib/minutes-templates";

  interface Props {
    api: Api;
    channel: Channel;
    userId: number;
    events: EventStream;
  }

  let { api, channel, userId, events }: Props = $props();

  let templates = $state<ChannelTemplate[]>([]);
  let loaded = $state(false);
  let busy = $state(false);
  let error = $state("");
  /** The template being edited: an id, "new", or none. */
  let editing = $state<number | "new" | null>(null);
  let name = $state("");
  let text = $state("");

  async function reload(): Promise<void> {
    try {
      templates = await loadTemplates(api, channel);
    } catch (err) {
      error = errorText(err);
    } finally {
      loaded = true;
    }
  }

  $effect(() => {
    void reload();
  });

  // Templates changed elsewhere; after a reconnect, whatever was missed.
  $effect(() =>
    events.on((e) => {
      if (e.type === "hello" || (e.type === "minutes_templates" && e.channel_id === channel.id)) void reload();
    }),
  );

  function edit(tpl: ChannelTemplate | null): void {
    editing = tpl ? tpl.id : "new";
    name = tpl?.name ?? "";
    text = tpl?.text ?? "";
    error = "";
  }

  async function save(): Promise<void> {
    if (!name.trim()) {
      error = t("templates.nameMissing");
      return;
    }
    busy = true;
    error = "";
    try {
      await saveTemplate(api, channel, userId, { name: name.trim(), text }, editing === "new" || editing === null ? undefined : editing);
      editing = null;
      await reload();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  async function remove(tpl: ChannelTemplate): Promise<void> {
    busy = true;
    error = "";
    try {
      await api.deleteMinutesTemplate(channel.id, tpl.id);
      if (editing === tpl.id) editing = null;
      await reload();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<section class="templates" aria-labelledby="templates-title">
  <h3 class="overline" id="templates-title">{t("templates.title")}</h3>
  {#if loaded}
    {#if templates.length > 0}
      <ul class="list">
        {#each templates as tpl (tpl.id)}
          <li>
            <span class="name">{tpl.name}</span>
            <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" disabled={busy} onclick={() => { edit(tpl); }}>{t("templates.edit")}</button>
            <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" disabled={busy} onclick={() => void remove(tpl)}>{t("templates.delete")}</button>
          </li>
        {/each}
      </ul>
    {/if}
    {#if editing !== null}
      <div class="editor">
        <label class="field">
          {t("templates.name")}
          <input
            bind:value={name}
            maxlength="64"
            onkeydown={(e) => {
              // Enter saves the template only.
              if (e.key === "Enter") {
                e.preventDefault();
                void save();
              }
            }}
          />
        </label>
        <label class="field">
          {t("templates.text")}
          <textarea class="mono" rows="10" bind:value={text} spellcheck="false"></textarea>
          <span class="hint">{t("templates.textHint")}</span>
        </label>
        <div class="actions">
          <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" disabled={busy} onclick={() => (editing = null)}>{t("common.cancel")}</button>
          <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" disabled={busy} onclick={() => void save()}>{t("templates.save")}</button>
        </div>
      </div>
    {:else if templates.length < maxTemplates}
      <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm add" disabled={busy} onclick={() => { edit(null); }}>{t("templates.add")}</button>
    {/if}
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</section>

<style>
  .templates {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }

  li {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font: 500 var(--pv-ts-label) var(--pv-sans);
  }

  .editor {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    padding: var(--space-3);
    border: 1px solid var(--line);
    border-radius: var(--pv-radius-md);
  }

  textarea.mono {
    padding: var(--space-2) var(--space-3);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    background: var(--bg-300);
    color: var(--fg);
    font: 400 var(--pv-ts-code) var(--pv-mono);
    resize: vertical;
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
  }

  .add {
    align-self: flex-start;
  }
</style>
