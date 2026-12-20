<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts" module>
  /** Compact head below this width. */
  const narrowPanel = 520;
</script>

<script lang="ts">
  import type { Snippet } from "svelte";

  import Avatar from "./Avatar.svelte";
  import ContextMenu from "./ContextMenu.svelte";
  import Icon from "./Icon.svelte";
  import IconButton from "./IconButton.svelte";
  import { t } from "../../lib/i18n.svelte";
  import type { MenuItem } from "../../lib/menu";
  import type { MinutesExport } from "../../lib/minutes-export";

  interface Writer {
    name: string;
    avatar?: string | undefined;
    /** Collaboration colour 1–6 (token peer-n). */
    peer: number;
    self: boolean;
  }

  interface Props {
    title: string;
    /** "Seit 19:02 · gestartet von Mara"; hidden in compact head. */
    caption: string;
    writers: Writer[];
    /** loading: initial state pending; syncing: own edits unsent. */
    status?: "loading" | "synced" | "syncing";
    /** Compact head (phones). */
    compact?: boolean;
    onExport: (kind: MinutesExport) => void;
    /** May post attachments in the channel. */
    canPost?: boolean;
    /** Absent: may not end the minutes. */
    onEnd?: (() => void) | undefined;
    /** FormatToolbar of the rich view. */
    toolbar?: Snippet | undefined;
    toolbarDock?: "top" | "bottom";
    children: Snippet;
  }

  let {
    title,
    caption,
    writers,
    status = "synced",
    compact = false,
    onExport,
    canPost = false,
    onEnd,
    toolbar,
    toolbarDock = "top",
    children,
  }: Props = $props();

  let menu = $state<{ x: number; y: number } | null>(null);
  let actions = $state<HTMLElement>();

  /** Panel width; narrow: compact head (#125). */
  let width = $state(0);
  const tight = $derived(compact || (width > 0 && width < narrowPanel));
  const shownWriters = $derived(tight ? 3 : 5);

  const exportItems = $derived<MenuItem[]>([
    { label: t("minutes.download"), onSelect: () => { onExport("download"); } },
    { label: t("minutes.copy"), onSelect: () => { onExport("copy"); } },
    { label: t("minutes.copyWiki"), onSelect: () => { onExport("wiki"); } },
    canPost
      ? { label: t("minutes.post"), onSelect: () => { onExport("post"); } }
      : { label: t("minutes.post"), hint: t("minutes.postForbidden"), disabled: true },
  ]);
  const items = $derived<MenuItem[]>(
    tight && onEnd ? [...exportItems, "separator", { label: t("minutes.end"), onSelect: onEnd }] : exportItems,
  );

  /** Opens the menu below the head's actions, right-aligned. */
  function openMenu(): void {
    const r = actions?.getBoundingClientRect();
    if (r) menu = { x: r.right, y: r.bottom + 4 };
  }
</script>

<!-- Design-system MinutesPanel: head above the document. -->
<section class={["pv-minutes", tight && "pv-minutes--compact"]} aria-label={title} bind:clientWidth={width}>
  <div class="pv-minutes__head">
    <Icon name="notes" size={18} />
    <div class="pv-minutes__titles">
      <h2 class="pv-minutes__title">{title}</h2>
      {#if caption && !tight}<span class="pv-minutes__caption">{caption}</span>{/if}
    </div>
    {#if status !== "synced"}
      <span class="pv-minutes__status" role="status">{t(status === "loading" ? "minutes.loading" : "minutes.syncing")}</span>
    {/if}
    {#if writers.length > 0}
      <ul class="pv-writers" aria-label={t("minutes.writing")}>
        {#each writers.slice(0, shownWriters) as w, i (i)}
          <li
            class="pv-writers__one"
            style:--pv-peer={w.self ? "var(--brass)" : `var(--peer-${String(w.peer)})`}
            title={w.name}
          >
            <Avatar name={w.name} src={w.avatar} size="sm" />
            <span class="pv-visually-hidden">{w.name}</span>
          </li>
        {/each}
        {#if writers.length > shownWriters}
          <li class="pv-writers__more">+{writers.length - shownWriters}</li>
        {/if}
      </ul>
    {/if}
    <div class="pv-minutes__actions" bind:this={actions}>
      {#if tight}
        <IconButton icon="more" size="sm" label={t("minutes.menu")} onclick={openMenu} />
      {:else}
        <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" aria-haspopup="menu" aria-expanded={menu !== null} onclick={openMenu}>
          <Icon name="download" size={16} />{t("minutes.export")}
        </button>
        {#if onEnd}
          <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={onEnd}>{t("minutes.end")}</button>
        {/if}
      {/if}
    </div>
  </div>
  {#if toolbar && toolbarDock === "top"}{@render toolbar()}{/if}
  <div class="pv-minutes__bodywrap">
    <div class="pv-minutes__body" aria-busy={status === "loading" || undefined}>{@render children()}</div>
  </div>
  {#if toolbar && toolbarDock === "bottom"}{@render toolbar()}{/if}
</section>

{#if menu}
  <ContextMenu
    x={menu.x}
    y={menu.y}
    alignEnd
    label={tight ? t("minutes.menu") : t("minutes.export")}
    {items}
    onClose={() => (menu = null)}
  />
{/if}
