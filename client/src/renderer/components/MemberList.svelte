<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { MemberGroup } from "../../shared/bridge";
  import type { Api, Channel, Member } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import { fold } from "../lib/motion";
  import { settings } from "../lib/settings.svelte";
  import MemberRow from "./MemberRow.svelte";
  import GroupHead from "./ui/GroupHead.svelte";

  interface Props {
    api: Api;
    members: Member[];
    channels: Channel[];
    /** Opens a member's profile beside the row. */
    onOpen: (m: Member, anchor: HTMLElement) => void;
    /** Open profile's trigger key; "list:<id>" for a row here. */
    openKey?: string | null;
    /** Opens a member's context menu at a window point. */
    onContext: (m: Member, x: number, y: number) => void;
  }

  let { api, members, channels, onOpen, openKey = null, onContext }: Props = $props();

  // Invisible listed as offline.
  const hidden = (m: Member): boolean => m.status === "offline" || m.status === "invisible";
  const online = $derived(members.filter((m) => !hidden(m)));
  const offline = $derived(members.filter(hidden));
  /** Folded sections (kept in the settings, as the channel list's). */
  const collapsed = $derived(new Set(settings.current.collapsed));

  function toggleGroup(g: MemberGroup): void {
    const next = collapsed.has(g)
      ? settings.current.collapsed.filter((x) => x !== g)
      : [...settings.current.collapsed, g];
    settings.update({ collapsed: next }).catch((err: unknown) => {
      console.warn("save collapsed", err);
    });
  }
</script>

<aside class="members" aria-label={t("members.title")}>
  {#if online.length > 0}
    <div class="group">
      <GroupHead label={t("members.online", { n: online.length })} folded={collapsed.has("online")} onToggle={() => { toggleGroup("online"); }} />
    </div>
    {#if !collapsed.has("online")}
    <ul in:fold out:fold={{ out: true }}>
      {#each online as m (m.id)}
        <MemberRow
          {api}
          member={m}
          {channels}
          open={openKey === `list:${String(m.id)}`}
          onopen={(anchor: HTMLElement) => {
            onOpen(m, anchor);
          }}
          oncontext={(x: number, y: number) => {
            onContext(m, x, y);
          }}
        />
      {/each}
    </ul>
    {/if}
  {/if}
  {#if offline.length > 0}
    <div class="group">
      <GroupHead label={t("members.offline", { n: offline.length })} folded={collapsed.has("offline")} onToggle={() => { toggleGroup("offline"); }} />
    </div>
    {#if !collapsed.has("offline")}
    <ul in:fold out:fold={{ out: true }}>
      {#each offline as m (m.id)}
        <MemberRow
          {api}
          member={m}
          {channels}
          open={openKey === `list:${String(m.id)}`}
          onopen={(anchor: HTMLElement) => {
            onOpen(m, anchor);
          }}
          oncontext={(x: number, y: number) => {
            onContext(m, x, y);
          }}
        />
      {/each}
    </ul>
    {/if}
  {/if}
</aside>

<style>
  /* Right-hand member list on bg-100. */
  .members {
    background: var(--bg-100);
    overflow: auto;
    padding: var(--space-4) var(--space-3);
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    min-height: 0;
  }

  .group {
    margin: var(--space-2) var(--space-2) 0;
  }

  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

</style>
