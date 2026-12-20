<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";

  import type { Api } from "../lib/api";
  import { avatarLimits, avatars, avatarTextParams, checkServerIcon } from "../lib/avatar.svelte";
  import type { Details } from "../lib/details.svelte";
  import { headerTemplates, isHeaderTemplate, type HeaderTemplate } from "../lib/header";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import Icon from "./ui/Icon.svelte";
  import ServerHead from "./ui/ServerHead.svelte";
  import SettingsSection from "./ui/SettingsSection.svelte";

  // Admin area "Name und Bild": server name, picture, sidebar head.

  interface Props {
    api: Api;
    /** Loaded facts; changes are written back into info. */
    details: Details;
    onIconChanged: (version: number | null) => void;
    onNameChanged: (name: string) => void;
    onSubtitleChanged: (subtitle: string) => void;
    onHeaderChanged: (template: HeaderTemplate) => void;
  }

  let { api, details, onIconChanged, onNameChanged, onSubtitleChanged, onHeaderChanged }: Props = $props();

  const info = $derived(details.info);
  const host = $derived(details.host);
  let iconError = $state("");
  let busy = $state(false);
  let input = $state<HTMLInputElement>();
  /** Server name draft, seeded from info. */
  let nameDraft = $state(untrack(() => details.info?.name ?? ""));
  let nameSaved = $state(false);
  let nameError = $state("");
  /** Subtitle draft, seeded from info. */
  let subtitleDraft = $state(untrack(() => details.info?.subtitle ?? ""));
  let subtitleSaved = $state(false);
  let subtitleError = $state("");
  const subtitleMax = $derived(info?.limits.server_subtitle_max ?? 64);
  let headerError = $state("");
  const templateName = $derived<Record<HeaderTemplate, string>>({
    calm: t("server.header.calm"),
    fibonacci: t("server.header.fibonacci"),
    seal: t("server.header.seal"),
    switcher: t("server.header.switcher"),
    watermark: t("server.header.watermark"),
  });
  let headerGroup = $state<HTMLDivElement>();
  const header = $derived<HeaderTemplate>(info && isHeaderTemplate(info.header) ? info.header : "calm");

  async function pickHeader(template: HeaderTemplate): Promise<void> {
    const current = details.info;
    if (!current || template === header) return;
    headerError = "";
    const before = current.header;
    details.info = { ...current, header: template };
    try {
      await api.setHeaderTemplate(template);
      onHeaderChanged(template);
    } catch (err) {
      details.info = { ...current, header: before };
      headerError = errorText(err);
    }
  }

  // Arrow keys within the radio group.
  function headerKey(e: KeyboardEvent): void {
    const i = headerTemplates.indexOf(header);
    let n: number | null = null;
    if (e.key === "ArrowRight" || e.key === "ArrowDown") n = (i + 1) % headerTemplates.length;
    if (e.key === "ArrowLeft" || e.key === "ArrowUp") n = (i + headerTemplates.length - 1) % headerTemplates.length;
    const next = n === null ? undefined : headerTemplates[n];
    if (n === null || !next) return;
    e.preventDefault();
    void pickHeader(next);
    headerGroup?.querySelectorAll<HTMLElement>("[role=radio]")[n]?.focus();
  }

  const iconVersion = $derived(info?.stats.icon_version ?? null);
  const iconUrl = $derived(avatars.serverIcon(api, iconVersion));
  const hintId = "server-icon-hint";

  async function saveName(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    nameError = "";
    nameSaved = false;
    try {
      const { name } = await api.setServerName(nameDraft);
      if (details.info) details.info = { ...details.info, name };
      nameDraft = name;
      nameSaved = true;
      onNameChanged(name);
    } catch (err) {
      nameError = errorText(err);
    }
  }

  async function saveSubtitle(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    subtitleError = "";
    subtitleSaved = false;
    try {
      const { subtitle } = await api.setServerSubtitle(subtitleDraft);
      if (details.info) details.info = { ...details.info, subtitle };
      subtitleDraft = subtitle;
      subtitleSaved = true;
      onSubtitleChanged(subtitle);
    } catch (err) {
      subtitleError = errorText(err, { max: subtitleMax });
    }
  }

  async function changeIcon(action: () => Promise<{ icon_version: number | null }>): Promise<void> {
    busy = true;
    iconError = "";
    try {
      const { icon_version } = await action();
      if (details.info) details.info = { ...details.info, stats: { ...details.info.stats, icon_version } };
      onIconChanged(icon_version);
    } catch (err) {
      iconError = errorText(err);
    } finally {
      busy = false;
    }
  }

  async function picked(e: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = "";
    if (!file) return;
    // Server limits, checked client-side.
    const problem = await checkServerIcon(file);
    if (problem) {
      iconError = t(problem, avatarTextParams);
      return;
    }
    await changeIcon(() => api.setServerIcon(file));
  }
</script>

<SettingsSection title={t("server.name")}>
  <form class="name-form" novalidate onsubmit={saveName}>
    <input
      bind:value={nameDraft}
      maxlength={info?.limits.server_name_max ?? 64}
      required
      aria-label={t("server.name")}
      aria-describedby="server-name-hint"
      oninput={() => (nameSaved = false)}
    />
    <button type="submit" class="pv-btn pv-btn--secondary" disabled={!nameDraft.trim() || nameDraft === info?.name}>
      {nameSaved ? t("server.nameSaved") : t("server.nameSave")}
    </button>
  </form>
  <p id="server-name-hint" class="hint">{t("server.nameHint", { max: info?.limits.server_name_max ?? 64 })}</p>
  {#if nameError}<p class="error" role="alert">{nameError}</p>{/if}
</SettingsSection>
<SettingsSection title={t("server.subtitle")}>
  <form class="name-form" novalidate onsubmit={saveSubtitle}>
    <input
      bind:value={subtitleDraft}
      maxlength={subtitleMax}
      aria-label={t("server.subtitle")}
      aria-describedby="server-subtitle-hint"
      oninput={() => (subtitleSaved = false)}
    />
    <button
      type="submit"
      class="pv-btn pv-btn--secondary"
      disabled={subtitleDraft.trim() === (info?.subtitle ?? "")}
    >
      {subtitleSaved ? t("server.nameSaved") : t("server.nameSave")}
    </button>
  </form>
  <p id="server-subtitle-hint" class="hint">{t("server.subtitleHint", { max: subtitleMax })}</p>
  {#if subtitleError}<p class="error" role="alert">{subtitleError}</p>{/if}
</SettingsSection>
<SettingsSection title={t("server.secIcon")}>
  <input bind:this={input} type="file" accept={avatarLimits.types.join(",")} hidden onchange={picked} />
  <div class="buttons">
    <button
      type="button"
      class="pv-btn pv-btn--secondary"
      disabled={busy}
      aria-describedby={hintId}
      onclick={() => input?.click()}
    >
      {t("server.iconUpload")}
    </button>
    {#if iconVersion !== null}
      <button
        type="button"
        class="pv-btn pv-btn--ghost"
        disabled={busy}
        onclick={() => changeIcon(() => api.deleteServerIcon())}
      >
        {t("server.iconRemove")}
      </button>
    {/if}
  </div>
  <p id={hintId} class="hint">{t("server.iconHint", avatarTextParams)}</p>
  {#if iconError}<p class="error" role="alert">{iconError}</p>{/if}
</SettingsSection>
<SettingsSection title={t("server.header")}>
  <div
    class="templates"
    role="radiogroup"
    aria-label={t("server.header")}
    tabindex="-1"
    onkeydown={headerKey}
    bind:this={headerGroup}
  >
    {#each headerTemplates as tpl (tpl)}
      {@const on = tpl === header}
      <button
        type="button"
        role="radio"
        aria-checked={on}
        tabindex={on ? 0 : -1}
        class={["template", on && "template--on"]}
        onclick={() => void pickHeader(tpl)}
      >
        <span class="template-frame" aria-hidden="true">
          <ServerHead template={tpl} name={info?.name ?? ""} subtitle={info?.subtitle ?? ""} address={host} icon={iconUrl} />
          <!-- Sidebar sketch below the head. -->
          <span class="template-nav">
            <span class="template-overline"></span>
            {#each [62, 48, 70, 54, 40] as width, i (i)}
              <span class="template-row"><Icon name="hash" size={14} /><span style:width="{width}%"></span></span>
            {/each}
          </span>
        </span>
        <span class="template-name">{templateName[tpl]}</span>
      </button>
    {/each}
  </div>
  {#if headerError}<p class="error" role="alert">{headerError}</p>{/if}
</SettingsSection>

<style>
  /* Head templates as in the sidebar. */
  .templates {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(248px, 1fr));
    align-items: start;
    gap: var(--space-3);
  }

  .template {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-2);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    background: transparent;
    color: var(--fg-muted);
    font: 500 var(--pv-ts-label) var(--pv-sans);
    text-align: left;
    cursor: pointer;
  }

  .template--on {
    border-color: var(--brass);
    box-shadow: inset 0 0 0 1px var(--brass);
    color: var(--fg);
  }

  .template:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .template:hover {
      color: var(--fg);
    }
  }

  /* Fixed tile height for all heads. */
  .template-frame {
    display: flex;
    flex-direction: column;
    width: 248px;
    max-width: 100%;
    height: 208px;
    border-radius: var(--pv-radius-sm);
    background: var(--bg-100);
    overflow: hidden;
    pointer-events: none;
  }

  /* Head at its own height. */
  .template-frame > :global(:first-child) {
    flex: none;
  }

  /* Sidebar sketch, fading out. */
  .template-nav {
    flex: 1 1 auto;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-3) var(--space-3) 0;
    overflow: hidden;
    mask-image: linear-gradient(to bottom, #000 30%, transparent);
  }

  /* No shrinking; overflow is clipped. */
  .template-nav > * {
    flex: none;
  }

  .template-overline {
    width: 40%;
    height: 6px;
    margin-bottom: 2px;
    border-radius: 3px;
    background: var(--line-strong);
  }

  .template-row {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    color: var(--fg-subtle);
  }

  .template-row > span {
    height: 8px;
    border-radius: 4px;
    background: var(--bg-400);
  }

  .buttons,
  .name-form {
    display: flex;
    gap: var(--space-2);
  }

  .hint {
    margin: 0;
  }
</style>
