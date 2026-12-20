<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Channel } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import type { Pane } from "../lib/panes.svelte";
  import EmojiText from "./ui/EmojiText.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";

  // Phone layout's top bar (pv-topbar): channel list, channel, members.

  interface Props {
    pane: Pane;
    /** The call's channel while the stage is shown. */
    stageChannel: Channel | null;
    /** The text channel open in the middle. */
    selected: Channel | null;
    /** People in the call. */
    inCall: number;
    serverName: string;
    /** Pending accounts have no member list. */
    pending: boolean;
    onNavigate: (pane: Pane) => void;
  }

  let { pane, stageChannel, selected, inCall, serverName, pending, onNavigate }: Props = $props();

  const title = $derived(
    pane === "nav"
      ? t("main.channels")
      : pane === "members"
        ? t("members.title")
        : stageChannel
          ? stageChannel.name
          : selected?.direct
            ? `@${selected.name}`
            : (selected?.name ?? ""),
  );
  /** The channel's kind (#55). */
  const icon = $derived<"hash" | "speaker" | null>(
    pane !== "content"
      ? null
      : stageChannel || selected?.kind === "voice"
        ? "speaker"
        : selected && !selected.direct
          ? "hash"
          : null,
  );
  const subtitle = $derived(
    pane !== "content" ? "" : stageChannel ? t("voice.inChannelCount", { count: String(inCall) }) : serverName,
  );
</script>

<header class="mobile-bar pv-topbar">
  <IconButton
    icon="menu"
    size="sm"
    label={t("main.showChannels")}
    pressed={pane === "nav"}
    onclick={() => {
      onNavigate(pane === "nav" ? "content" : "nav");
    }}
  />
  <div class="pv-topbar__title">
    <span class="pv-topbar__name">
      {#if icon}<Icon name={icon} size={18} />{/if}
      <EmojiText text={title} />
    </span>
    {#if subtitle}<span class="pv-topbar__sub">{subtitle}</span>{/if}
  </div>
  {#if !pending}
    <IconButton
      icon="users"
      size="sm"
      label={t("main.showMembers")}
      pressed={pane === "members"}
      onclick={() => {
        onNavigate(pane === "members" ? "content" : "members");
      }}
    />
  {:else}
    <span class="pv-topbar__spacer"></span>
  {/if}
</header>

<style>
  .mobile-bar {
    display: none;
  }

  @media (width < 700px) {
    .mobile-bar {
      display: flex;
    }
  }
</style>
