<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import Avatar from "./Avatar.svelte";
  import Badge from "./Badge.svelte";
  import { unreadLabel } from "../../lib/format";
  import { t } from "../../lib/i18n.svelte";

  // Sidebar DM: ChannelItem with the other member's avatar and name, no tools.

  interface Props {
    name: string;
    avatar: string | undefined;
    active?: boolean;
    /** Unread messages from others (0: none). */
    unread?: number;
    onclick: () => void;
  }

  let { name, avatar, active = false, unread = 0, onclick }: Props = $props();
</script>

<div class="pv-channel-wrap">
  <button
    type="button"
    class={["pv-channel", "direct", active && "pv-channel--active", unread > 0 && !active && "pv-channel--unread"]}
    aria-current={active ? "page" : undefined}
    {onclick}
  >
    <Avatar {name} src={avatar} size="sm" />
    <span class="pv-channel__name">{name}</span>
    {#if unread > 0 && !active}
      <Badge tone="count"><span aria-hidden="true">{unreadLabel(unread)}</span><span class="pv-visually-hidden">{t("main.unreadCount", { count: unreadLabel(unread) })}</span></Badge>
    {/if}
  </button>
</div>

<style>
  /* Avatar in the icon slot. */
  .direct {
    gap: var(--space-2);
  }
</style>
