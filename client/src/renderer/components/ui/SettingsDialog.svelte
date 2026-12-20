<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts" generics="T extends string">
  import { onMount, tick, untrack, type Snippet } from "svelte";

  import { onBack } from "../../lib/back";
  import { trapTab } from "../../lib/focus-trap";
  import { t } from "../../lib/i18n.svelte";
  import Icon from "./Icon.svelte";
  import IconButton from "./IconButton.svelte";
  import type { IconName } from "./icons";
  import Logo from "./Logo.svelte";
  import SettingsItem from "./SettingsItem.svelte";

  // The design system's SettingsDialog: split from 640 px dialog width, else stack.
  // Optional groups: heading per group; scope line follows the open area's group.

  interface Area {
    id: T;
    label: string;
    icon: IconName;
    /** One line under the name in the narrow list. */
    summary: string;
  }

  interface Group {
    id: string;
    /** Heading over its areas; not an entry. */
    label: string;
    /** The line under the title while one of its areas is open. */
    scope: string;
    /** Empty: group hidden. */
    areas: Area[];
  }

  interface Props {
    /** A flat list of areas, or … */
    areas?: Area[] | undefined;
    /** … the areas in groups. */
    groups?: Group[] | undefined;
    /** Divider line between groups. */
    groupLines?: boolean | undefined;
    value: T;
    onchange: (id: T) => void;
    onClose: () => void;
    /** The row "About Palaver" under the list, with the version. */
    onAbout?: (() => void) | undefined;
    version?: string | undefined;
    /** Dialog-wide action rows above "About Palaver". */
    footActions?: FootAction[] | undefined;
    /** Defaults: "Einstellungen", "Gilt nur für dieses Gerät", "Alle Einstellungen", "Bereiche". */
    title?: string | undefined;
    scope?: string | undefined;
    backLabel?: string | undefined;
    areasLabel?: string | undefined;
    /** Narrow: opens straight in the area (value); back then closes, as it came from elsewhere. */
    initialDetail?: boolean | undefined;
    /** The area's content. */
    content: Snippet<[T]>;
  }

  interface FootAction {
    id: string;
    label: string;
    icon: IconName;
    /** May change ("Kopiert"); announced. */
    summary?: string | undefined;
    onclick: () => void;
  }

  let {
    areas: flat = [],
    groups: allGroups,
    groupLines = false,
    value,
    onchange,
    onClose,
    onAbout,
    version,
    footActions = [],
    title,
    scope,
    backLabel,
    areasLabel,
    initialDetail = false,
    content,
  }: Props = $props();

  // Derived: follow the UI language.
  const titleText = $derived(title ?? t("common.settings"));
  const scopeText = $derived(scope ?? t("settings.scope"));
  /** Opened straight in an area and not left yet: back closes. */
  let direct = $state(untrack(() => initialDetail));
  const backText = $derived(direct ? t("common.back") : (backLabel ?? t("settings.allSettings")));
  const areasText = $derived(areasLabel ?? t("settings.areas"));

  /** Min dialog width for the split layout, in px. */
  const splitMin = 640;

  let dialog = $state<HTMLDivElement>();
  let width = $state(0);
  // Unmeasured: window width minus margin.
  const split = $derived((width || window.innerWidth - 32) >= splitMin);
  /** Stack: an area is open instead of the list. */
  let detail = $state(untrack(() => initialDetail));
  const stackDetail = $derived(!split && detail);
  const groups = $derived(allGroups?.filter((g) => g.areas.length > 0));
  const areas = $derived(groups ? groups.flatMap((g) => g.areas) : flat);
  const current = $derived(areas.find((a) => a.id === value) ?? areas[0]);
  const currentGroup = $derived(groups?.find((g) => g.areas.some((a) => a.id === current?.id)));
  // Split: open area's group scope; else the dialog's.
  const headScope = $derived(split && currentGroup ? currentGroup.scope : scopeText);
  // Stack detail kicker: group label.
  const kicker = $derived(currentGroup?.label ?? titleText);

  let nav = $state<HTMLDivElement>();
  // Scrolls the chosen entry into view.
  $effect(() => {
    if (stackDetail) return;
    const item = nav?.querySelector<HTMLElement>(`[data-section="${current?.id ?? ""}"]`);
    if (!nav || !item) return;
    const n = nav.getBoundingClientRect();
    const r = item.getBoundingClientRect();
    if (r.top < n.top) nav.scrollTop -= n.top - r.top + 8;
    else if (r.bottom > n.bottom) nav.scrollTop += r.bottom - n.bottom + 8;
  });

  let heading = $state<HTMLHeadingElement>();
  /** Row an area was opened from; refocused on back. */
  let lastRow: T | null = null;

  // Split → stack: stays in the open area.
  let wasSplit = untrack(() => split);
  $effect(() => {
    const now = split;
    untrack(() => {
      if (wasSplit && !now) detail = true;
      wasSplit = now;
    });
  });

  function row(id: T): HTMLElement | null {
    return dialog?.querySelector<HTMLElement>(`[data-section="${id}"]`) ?? null;
  }

  /** Split: the tab shows its area; stack: the row opens it. */
  function choose(id: T): void {
    if (split) onchange(id);
    else openDetail(id);
  }

  function openDetail(id: T): void {
    direct = false;
    lastRow = id;
    onchange(id);
    detail = true;
    void tick().then(() => heading?.focus());
  }

  function back(): void {
    if (direct) {
      onClose();
      return;
    }
    detail = false;
    void tick().then(() => row(lastRow ?? value)?.focus());
  }

  // Focuses the chosen row; restores focus on close.
  onMount(() => {
    const before = document.activeElement;
    if (stackDetail) heading?.focus();
    else row(value)?.focus();
    return () => {
      if (before instanceof HTMLElement) before.focus();
    };
  });

  // Android back: leaves the area, then closes.
  $effect(() =>
    onBack(() => {
      if (stackDetail) back();
      else onClose();
      return true;
    }),
  );

  function onKey(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.stopPropagation();
      if (stackDetail) back();
      else onClose();
      return;
    }
    trapTab(e, dialog);
  }

  const navKeys: Record<string, number | "first" | "last"> = { ArrowDown: 1, ArrowUp: -1, Home: "first", End: "last" };

  function onNavKey(e: KeyboardEvent & { currentTarget: HTMLElement }): void {
    const step = navKeys[e.key];
    if (step === undefined) return;
    const items = [...e.currentTarget.querySelectorAll<HTMLElement>("[data-section]")];
    const i = items.indexOf(document.activeElement as HTMLElement);
    const n = step === "first" ? 0 : step === "last" ? items.length - 1 : (i + step + items.length) % items.length;
    const next = items[n];
    if (!next) return;
    e.preventDefault();
    next.focus();
    // Split: selection follows focus.
    const area = areas.find((x) => x.id === next.dataset.section);
    if (split && area) onchange(area.id);
  }
</script>

<div
  class="pv-modal pv-modal--settings"
  role="presentation"
  onmousedown={(e) => {
    if (e.target === e.currentTarget) onClose();
  }}
>
  <div
    class={[
      "pv-settings",
      split ? "pv-settings--split" : "pv-settings--stack",
      stackDetail && "pv-settings--detail",
      groupLines && "pv-settings--grouplines",
    ]}
    role="dialog"
    aria-modal="true"
    aria-labelledby={stackDetail ? "settings-kicker settings-title" : "settings-title"}
    tabindex="-1"
    bind:this={dialog}
    bind:clientWidth={width}
    onkeydown={onKey}
  >
    <div class="pv-settings__head">
      {#if stackDetail}
        <IconButton icon="chevron-left" size="sm" class="pv-settings__back" label={backText} onclick={back} />
      {/if}
      <div class="pv-settings__titles">
        {#if stackDetail}<span class="pv-settings__kicker" id="settings-kicker">{kicker}</span>{/if}
        <h2 class="pv-settings__title" id="settings-title" tabindex="-1" bind:this={heading}>
          {stackDetail && current ? current.label : titleText}
        </h2>
        {#if !stackDetail}<span class="pv-settings__scope">{headScope}</span>{/if}
      </div>
      <!-- "plus", rotated 45° by .pv-settings__close -->
      <IconButton icon="plus" size="sm" class="pv-settings__close" label={t("common.close")} onclick={onClose} />
    </div>
    <div class="pv-settings__main">
      <div class="pv-settings__nav" hidden={stackDetail} bind:this={nav}>
        <div
          class={["pv-settings__list", groups && "pv-settings__list--grouped"]}
          role={split ? "tablist" : undefined}
          aria-orientation={split ? "vertical" : undefined}
          aria-label={areasText}
          onkeydown={onNavKey}
        >
          {#if groups}
            {#each groups as group (group.id)}
              <div class="pv-settings__group" role="group" aria-labelledby="settings-group-{group.id}">
                <!-- Group heading; not focusable. -->
                <svelte:element this={split ? "div" : "h3"} class="pv-settings__grouplabel" id="settings-group-{group.id}">
                  {group.label}
                </svelte:element>
                {#each group.areas as area (area.id)}
                  <SettingsItem
                    {...area}
                    on={area.id === current?.id}
                    {split}
                    onclick={() => {
                      choose(area.id);
                    }}
                  />
                {/each}
              </div>
            {/each}
          {:else}
            {#each areas as area (area.id)}
              <SettingsItem
                {...area}
                on={area.id === current?.id}
                {split}
                onclick={() => {
                  choose(area.id);
                }}
              />
            {/each}
          {/if}
        </div>
      </div>
      {#if current && (split || detail)}
        <div
          class="pv-settings__panel"
          id="settings-panel"
          role={split ? "tabpanel" : "region"}
          aria-labelledby={split ? `settings-tab-${current.id}` : "settings-title"}
        >
          {#if split}<h3 class="pv-settings__heading">{current.label}</h3>{/if}
          <div class="pv-settings__content">{@render content(current.id)}</div>
        </div>
      {/if}
      <!-- Foot after the panel in DOM order. -->
      {#if (onAbout !== undefined || footActions.length > 0) && (split || !detail)}
        <div class="pv-settings__foot">
          {#each footActions as action (action.id)}
            <button type="button" class="pv-settings__item pv-settings__about" onclick={action.onclick}>
              <Icon name={action.icon} size={20} />
              <span class="pv-settings__itemtext">
                <span class="pv-settings__label">{action.label}</span>
                {#if action.summary}<span class="pv-settings__summary" aria-live="polite">{action.summary}</span>{/if}
              </span>
            </button>
          {/each}
          {#if onAbout}
            <button type="button" class="pv-settings__item pv-settings__about" onclick={onAbout}>
              <Logo size={20} />
              <span class="pv-settings__itemtext">
                <span class="pv-settings__label">{t("common.about")}</span>
                {#if version}<span class="pv-settings__summary">{version}</span>{/if}
              </span>
            </button>
          {/if}
        </div>
      {/if}
    </div>
  </div>
</div>
