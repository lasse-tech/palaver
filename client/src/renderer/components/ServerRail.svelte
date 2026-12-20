<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { Api } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { unreadLabel } from "../lib/format";
  import { t } from "../lib/i18n.svelte";
  import type { MenuItem } from "../lib/menu";
  import { pointer } from "../lib/pointer.svelte";
  import { calls, type ServerLink } from "../lib/servers.svelte";
  import { sortable } from "../lib/sortable";
  import PopupMenu from "./PopupMenu.svelte";
  import Badge from "./ui/Badge.svelte";
  import Icon from "./ui/Icon.svelte";
  import ServerIcon from "./ui/ServerIcon.svelte";

  // The servers signed in to, left of the channel list (#135; design canvas "Palaver – Mehrere Server").

  interface Props {
    servers: ServerLink[];
    /** The shown server. */
    active: string;
    /** Inside the folded sidebar's rail: no own background or edge. */
    embedded?: boolean;
    onSelect: (server: string) => void;
    /** Absent: no "+" (the web client stays with its server). */
    onAdd?: (() => void) | undefined;
    onReorder: (servers: string[]) => void;
    /** Takes a signed-out server out of the rail. */
    onRemove: (server: string) => void;
  }

  let { servers, active, embedded = false, onSelect, onAdd, onReorder, onRemove }: Props = $props();

  let menu = $state<{ link: ServerLink; x: number; y: number } | null>(null);

  /** The picture's URL once loaded, else the copy kept on this device; the API object only names the server. */
  function picture(link: ServerLink): string | undefined {
    return avatars.serverIcon(new Api(link.server), link.iconVersion) ?? link.savedIcon ?? undefined;
  }

  function label(link: ServerLink): string {
    const name = link.name || link.host;
    if (link.signedOut) return t("servers.signedOut", { name });
    if (calls.holder?.server === link.server) return t("servers.inCall", { name });
    if (link.alerts > 0) return t("servers.alerts", { name, count: String(link.alerts) });
    if (link.unread > 0) return t("servers.unread", { name });
    return name;
  }

  function move(link: ServerLink, by: number): void {
    const order = servers.map((s) => s.server);
    const at = order.indexOf(link.server);
    const to = at + by;
    if (at < 0 || to < 0 || to >= order.length) return;
    order.splice(at, 1);
    order.splice(to, 0, link.server);
    onReorder(order);
  }

  const items = $derived.by((): MenuItem[] => {
    if (!menu) return [];
    const link = menu.link;
    const out: MenuItem[] = [];
    if (!link.signedOut) {
      if (link.unread > 0) out.push({ label: t("channel.markRead"), onSelect: () => void link.markAllRead() });
      out.push(
        { label: t("servers.details"), onSelect: () => { link.openSettings("server"); } },
        { label: t("common.settings"), onSelect: () => { link.openSettings("general"); } },
      );
      if (!window.palaver.scanQrCode) out.push({ label: t("phone.title"), onSelect: () => { link.showPhoneCode(); } });
    }
    // Touch: long-press opens this menu, so sorting goes through it.
    if (pointer.touch && servers.length > 1) {
      const at = servers.indexOf(link);
      if (at > 0) out.push({ label: t("servers.moveUp"), onSelect: () => { move(link, -1); } });
      if (at < servers.length - 1) out.push({ label: t("servers.moveDown"), onSelect: () => { move(link, 1); } });
    }
    if (out.length > 0) out.push("separator");
    out.push(
      link.signedOut
        ? { label: t("servers.remove"), danger: true, onSelect: () => { onRemove(link.server); } }
        : { label: t("main.signOut"), danger: true, onSelect: () => { link.signOut(); } },
    );
    return out;
  });
</script>

<nav class={["pv-srvrail", pointer.touch && "pv-srvrail--touch", embedded && "embedded"]} aria-label={t("servers.label")}>
  <div
    class="list"
    use:sortable={{
      group: "servers",
      ids: servers.map((_, i) => i),
      enabled: servers.length > 1,
      onmove: (ids) => {
        onReorder(ids.map((i) => servers[i]?.server ?? "").filter(Boolean));
      },
    }}
  >
    {#each servers as link, i (link.server)}
      {@const current = link.server === active}
      {@const src = picture(link)}
      <div
        class={[
          "pv-srvrail__item",
          current && "pv-srvrail__item--active",
          link.unread > 0 && "pv-srvrail__item--unread",
          link.signedOut && "signed-out",
        ]}
        data-sort-id={i}
        draggable={servers.length > 1 && !pointer.touch ? "true" : undefined}
      >
        {#if current || link.unread > 0}<span class="pv-srvrail__pip" aria-hidden="true"></span>{/if}
        <button
          type="button"
          class="pv-srvrail__btn"
          aria-label={label(link)}
          aria-current={current ? "true" : undefined}
          onclick={() => {
            onSelect(link.server);
          }}
          oncontextmenu={(e) => {
            e.preventDefault();
            // Locked: no view behind it, so nothing to offer.
            if (link.locked) return;
            menu = { link, x: e.clientX, y: e.clientY };
          }}
        >
          <ServerIcon
            {src}
            size={src ? (pointer.touch ? 36 : 32) : pointer.touch ? 44 : 40}
            name={link.name || link.host}
            active={current}
          />
        </button>
        {#if link.alerts > 0}
          <span class="pv-srvrail__count" aria-hidden="true"><Badge tone="count">{unreadLabel(link.alerts)}</Badge></span>
        {/if}
        {#if calls.holder?.server === link.server}
          <span class="pv-srvrail__call" aria-hidden="true"><Icon name="speaker" size={12} /></span>
        {/if}
        {#if !pointer.touch}
          <span class="pv-srvrail__tip" role="tooltip">
            <span class="pv-srvrail__tipname">{link.name || link.host}</span>
            <span class="pv-srvrail__tipaddr">{link.host}</span>
          </span>
        {/if}
      </div>
    {/each}
  </div>
  {#if onAdd}
    <span class="pv-srvrail__sep"></span>
    <div class="pv-srvrail__item pv-srvrail__item--add">
      <button type="button" class="pv-srvrail__btn" aria-label={t("servers.add")} title={t("servers.add")} onclick={onAdd}>
        <Icon name="plus" size={22} />
      </button>
    </div>
  {/if}
</nav>

{#if menu}
  <PopupMenu
    x={menu.x}
    y={menu.y}
    label={t("servers.menu", { name: menu.link.name || menu.link.host })}
    {items}
    onClose={() => (menu = null)}
  />
{/if}

<style>
  .list {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  /* Inside the folded sidebar's rail (SidebarRail): its background and edge. */
  .embedded {
    width: 100%;
    padding: 0;
    background: none;
    border: 0;
  }

  .embedded .pv-srvrail__call {
    box-shadow: 0 0 0 3px var(--bg-100);
  }

  /* Signed out: still in the rail, dimmed until signed in again. */
  .signed-out .pv-srvrail__btn {
    opacity: 0.45;
  }

  .pv-srvrail__item:global(.sort-dragging) {
    opacity: 0.4;
  }

  .pv-srvrail__item:global(.sort-before) {
    box-shadow: inset 0 2px 0 var(--focus);
  }

  .pv-srvrail__item:global(.sort-after) {
    box-shadow: inset 0 -2px 0 var(--focus);
  }
</style>
