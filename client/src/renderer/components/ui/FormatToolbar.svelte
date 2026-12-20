<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import ContextMenu from "./ContextMenu.svelte";
  import Field from "./Field.svelte";
  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons";
  import Popover from "./Popover.svelte";
  import { t } from "../../lib/i18n.svelte";
  import type { MenuItem } from "../../lib/menu";
  import type { MinutesEditorControl } from "../../lib/minutes-control.svelte";
  import { type FormatCommand, formatKeys } from "../../lib/minutes-keys";
  import { comboAria, comboLabel } from "../../lib/shortcuts";

  // Design system FormatToolbar for formatted minutes; one tab stop, arrows, Escape to the document; compact: "more" menu.

  interface Props {
    control: MinutesEditorControl;
    /** "bottom": docked above the phone keyboard. */
    dock?: "top" | "bottom";
    /** undefined: automatic by width. */
    compact?: boolean | undefined;
    disabled?: boolean;
  }

  let { control, dock = "top", compact: forced, disabled = false }: Props = $props();

  type Key = FormatCommand | "block" | "more";

  let box = $state<HTMLDivElement>();
  let width = $state<number | null>(null);
  /** Measured width of the full row. */
  let full = $state(0);
  let menu = $state<{ which: "block" | "more"; x: number; y: number } | null>(null);
  let current = $state<Key>("block");

  const off = $derived(disabled || !control.ready);
  const up = $derived(dock === "bottom");
  const compact = $derived(forced ?? (width !== null && full > 0 && width < full));
  const st = $derived(control.state);
  const heading = $derived(st.block === "h1" || st.block === "h2" || st.block === "h3");

  const names = $derived<Record<"p" | "h1" | "h2" | "h3", string>>({ p: t("fmt.text"), h1: t("fmt.h1"), h2: t("fmt.h2"), h3: t("fmt.h3") });
  const blockName = $derived(names[heading ? (st.block as "h1" | "h2" | "h3") : "p"]);

  $effect(() => {
    if (forced !== undefined || !box) return;
    const el = box;
    const ro = new ResizeObserver(() => {
      width = el.getBoundingClientRect().width;
    });
    ro.observe(el);
    return () => {
      ro.disconnect();
    };
  });

  // Measure the full row's width.
  $effect(() => {
    // Re-runs on row change.
    if (compact || !box || row.length === 0) return;
    const el = box;
    const cs = getComputedStyle(el);
    let need = parseFloat(cs.paddingLeft) + parseFloat(cs.paddingRight) + parseFloat(cs.columnGap || "0") * Math.max(0, el.children.length - 1);
    for (const c of el.children) {
      const m = getComputedStyle(c);
      need += c.getBoundingClientRect().width + parseFloat(m.marginLeft) + parseFloat(m.marginRight);
    }
    if (Math.abs(need - full) > 1) full = need;
  });

  const order = $derived<Key[]>(
    compact ? ["block", "bold", "italic", "li", "task", "link", "more"] : ["block", "bold", "italic", "code", "link", "li", "ol", "task", "quote"],
  );
  const focusKey = $derived(order.includes(current) ? current : "block");

  function pressed(cmd: FormatCommand): boolean {
    if (cmd === "bold" || cmd === "italic" || cmd === "code" || cmd === "link") return st[cmd];
    return st.block === cmd;
  }

  /** Shortcut of a menu entry; empty if none. */
  function hintFor(cmd: FormatCommand): string {
    const combo = formatKeys[cmd];
    return combo ? comboLabel(combo) : "";
  }

  function ariaKeys(cmd: FormatCommand): string | undefined {
    const combo = formatKeys[cmd];
    return combo ? comboAria(combo) : undefined;
  }

  function tip(label: string, cmd: FormatCommand): string {
    const combo = formatKeys[cmd];
    return combo ? `${label} (${comboLabel(combo)})` : label;
  }

  function onKey(e: KeyboardEvent): void {
    const target = e.target instanceof HTMLElement ? e.target : null;
    const key = target?.dataset.fmt as Key | undefined;
    if (!key) return;
    if (e.key === "Escape" && !menu) {
      e.preventDefault();
      control.focus();
      return;
    }
    const i = order.indexOf(key);
    const next = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: order.length - 1 }[e.key];
    if (next === undefined || i < 0) return;
    e.preventDefault();
    const k = order[(next + order.length) % order.length];
    box?.querySelector<HTMLElement>(`[data-fmt="${String(k)}"]`)?.focus();
  }

  function openMenu(which: "block" | "more", el: HTMLElement): void {
    if (menu?.which === which) {
      menu = null;
      return;
    }
    const r = el.getBoundingClientRect();
    menu = { which, x: which === "more" ? r.right : r.left, y: up ? r.top - 4 : r.bottom + 4 };
  }

  function closeMenu(): void {
    const which = menu?.which;
    menu = null;
    if (which) box?.querySelector<HTMLElement>(`[data-fmt="${which}"]`)?.focus();
  }

  const blockItems = $derived<MenuItem[]>(
    (["p", "h1", "h2", "h3"] as const).map((k) => ({
      label: names[k],
      checked: k === "p" ? !heading : st.block === k,
      hint: hintFor(k),
      labelClass: `pv-fmt__opt--${k}`,
      onSelect: () => {
        control.run(k);
      },
    })),
  );

  const moreItems = $derived<MenuItem[]>(
    ([
      ["ol", "list-ordered", t("fmt.numbers")],
      ["quote", "quote", t("fmt.quote")],
      ["code", "code", t("fmt.code")],
    ] as const).map(([cmd, icon, label]) => ({
      label,
      icon,
      hint: hintFor(cmd),
      onSelect: () => {
        control.run(cmd);
      },
    })),
  );

  type Def = [FormatCommand, IconName, string];
  const defs = $derived<Record<"bold" | "italic" | "code" | "link" | "li" | "ol" | "task" | "quote", Def>>({
    bold: ["bold", "bold", t("fmt.bold")],
    italic: ["italic", "italic", t("fmt.italic")],
    code: ["code", "code", t("fmt.code")],
    link: ["link", "link", t("fmt.link")],
    li: ["li", "list", t("fmt.bullets")],
    ol: ["ol", "list-ordered", t("fmt.numbers")],
    task: ["task", "list-checks", t("fmt.tasks")],
    quote: ["quote", "quote", t("fmt.quote")],
  });
  /** Toolbar row; compact moves numbering, quote and code under "more". */
  const row = $derived<(Def | "sep" | "block" | "more")[]>(
    compact
      ? ["block", defs.bold, defs.italic, defs.li, defs.task, defs.link, "more"]
      : ["block", "sep", defs.bold, defs.italic, defs.code, defs.link, "sep", defs.li, defs.ol, defs.task, defs.quote],
  );
  /** Button wrappers; link editor anchors at the link button. */
  const wraps = $state<Partial<Record<FormatCommand, HTMLDivElement>>>({});
  const linkWrap = $derived(wraps.link);

  /** Keeps the editor selection on toolbar clicks. */
  function keep(e: MouseEvent): void {
    e.preventDefault();
  }

  // Link editor fields, from the control.
  let href = $state("");
  let text = $state("");
  $effect(() => {
    const l = control.link;
    if (l?.open) {
      href = l.href;
      text = l.text;
    }
  });
</script>

<div
  bind:this={box}
  class={["pv-fmt", compact && "pv-fmt--compact", up && "pv-fmt--dock"]}
  role="toolbar"
  tabindex="-1"
  aria-label={t("fmt.toolbar")}
  aria-disabled={off || undefined}
  onkeydown={onKey}
>
  {#each row as item, i (i)}
    {#if item === "sep"}
      <span class="pv-fmt__sep" aria-hidden="true"></span>
    {:else if item === "block"}
      <div class="pv-fmt__wrap">
        <button
          type="button"
          class={compact ? "pv-iconbtn pv-iconbtn--sm" : "pv-btn pv-btn--ghost pv-btn--sm pv-fmt__block"}
          aria-label={`${t("fmt.block")}: ${blockName}`}
          title={t("fmt.block")}
          aria-pressed={compact ? heading : undefined}
          aria-haspopup="menu"
          aria-expanded={menu?.which === "block"}
          disabled={off}
          data-fmt="block"
          tabindex={focusKey === "block" ? 0 : -1}
          onmousedown={keep}
          onfocus={() => (current = "block")}
          onclick={(e) => {
            openMenu("block", e.currentTarget);
          }}
        >
          {#if compact}
            <Icon name="heading" size={18} />
          {:else}
            <span class="pv-fmt__blocklabel">{blockName}</span>
            <Icon name="chevron-down" size={16} />
          {/if}
        </button>
      </div>
    {:else if item === "more"}
      <div class="pv-fmt__wrap pv-fmt__wrap--end">
        <button
          type="button"
          class="pv-iconbtn pv-iconbtn--sm"
          aria-label={t("fmt.more")}
          title={t("fmt.more")}
          aria-pressed={st.block === "ol" || st.block === "quote" || st.code}
          aria-haspopup="menu"
          aria-expanded={menu?.which === "more"}
          disabled={off}
          data-fmt="more"
          tabindex={focusKey === "more" ? 0 : -1}
          onmousedown={keep}
          onfocus={() => (current = "more")}
          onclick={(e) => {
            openMenu("more", e.currentTarget);
          }}
        >
          <Icon name="more" size={18} />
        </button>
      </div>
    {:else}
      {@const [cmd, icon, label] = item}
      <div class="pv-fmt__wrap" bind:this={wraps[cmd]}>
        <button
          type="button"
          class="pv-iconbtn pv-iconbtn--sm"
          aria-label={label}
          title={tip(label, cmd)}
          aria-keyshortcuts={ariaKeys(cmd)}
          aria-pressed={pressed(cmd)}
          aria-haspopup={cmd === "link" ? "dialog" : undefined}
          aria-expanded={cmd === "link" ? control.link?.open === true : undefined}
          disabled={off}
          data-fmt={cmd}
          tabindex={focusKey === cmd ? 0 : -1}
          onmousedown={keep}
          onfocus={() => (current = cmd)}
          onclick={() => {
            control.run(cmd);
          }}
        >
          <Icon name={icon} size={18} />
        </button>
      </div>
    {/if}
  {/each}
</div>

{#if menu}
  <ContextMenu
    x={menu.x}
    y={menu.y}
    above={up}
    alignEnd={menu.which === "more"}
    label={menu.which === "block" ? t("fmt.block") : t("fmt.more")}
    items={menu.which === "block" ? blockItems : moreItems}
    onClose={closeMenu}
  />
{/if}

{#if control.link?.open && linkWrap}
  {@const link = control.link}
  <Popover
    anchor={linkWrap}
    placement={up ? "top" : "bottom"}
    labelledBy="pv-linkedit-title"
    label={t("fmt.link")}
    onClose={() => {
      control.closeLink();
    }}
  >
    <form
      class="pv-linkedit pv-linkedit__pop"
      onsubmit={(e) => {
        e.preventDefault();
        if (href.trim()) control.applyLink(href.trim(), text);
      }}
    >
      <span class="pv-visually-hidden" id="pv-linkedit-title">{t("fmt.link")}</span>
      {#if link.needsText}
        <Field id="pv-linkedit-text" label={t("link.text")}>
          <input id="pv-linkedit-text" class="pv-input" bind:value={text} />
        </Field>
      {/if}
      <Field id="pv-linkedit-href" label={t("link.address")} hint={link.existing ? t("link.hint", { key: comboLabel("Mod") }) : undefined}>
        <input
          id="pv-linkedit-href"
          class="pv-input"
          type="url"
          inputmode="url"
          placeholder="https://"
          autocomplete="off"
          spellcheck="false"
          bind:value={href}
        />
      </Field>
      <div class="pv-linkedit__foot">
        {#if link.existing}
          <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm pv-linkedit__remove" onclick={() => { control.removeLink(); }}>
            {t("link.remove")}
          </button>
        {/if}
        <span class="pv-linkedit__gap"></span>
        {#if link.existing && /^(https?:|mailto:)/i.test(href.trim())}
          <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" onclick={() => void window.palaver.openExternal(href.trim())}>
            {t("link.open")}
          </button>
        {/if}
        <button type="submit" class="pv-btn pv-btn--primary pv-btn--sm" disabled={!href.trim()}>{t("link.apply")}</button>
      </div>
    </form>
  </Popover>
{/if}
