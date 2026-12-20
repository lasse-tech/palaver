<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { VideoTrack as LkVideoTrack } from "livekit-client";

  import { t } from "../../lib/i18n.svelte";
  import VideoTrack from "../VideoTrack.svelte";
  import Avatar from "./Avatar.svelte";
  import Badge from "./Badge.svelte";
  import GuestBadge from "./GuestBadge.svelte";
  import Icon from "./Icon.svelte";

  interface Props {
    name: string;
    /** Profile picture URL, if loaded. */
    avatar?: string | undefined;
    speaking?: boolean;
    muted?: boolean;
    deafened?: boolean;
    /** A guest without account (#170). */
    guest?: boolean;
    /** Shows the shared screen instead of the avatar. */
    screen?: LkVideoTrack | null;
    class?: string;
  }

  let {
    name,
    avatar,
    speaking = false,
    muted = false,
    deafened = false,
    guest = false,
    screen = null,
    class: className = "",
  }: Props = $props();

  const label = $derived(screen ? t("voice.screenOf", { name }) : name);
</script>

<div class={["pv-tile", speaking && !screen && "pv-tile--speaking", screen && "pv-tile--screen", className]}>
  {#if screen}
    <div class="pv-tile__screen"><VideoTrack track={screen} {label} /></div>
    <span class="pv-tile__badge"><Badge tone="live" dot>{t("voice.liveBadge")}</Badge></span>
  {:else}
    <Avatar {name} src={avatar} size="lg" {speaking} />
  {/if}
  <span class="pv-tile__label">
    {#if muted && !screen}<Icon name="mic-off" size={14} label={t("voice.muted")} />{/if}
    {#if deafened && !screen}<Icon name="headphones-off" size={14} label={t("voice.deafened")} />{/if}
    <span class="name">{label}</span>
    {#if guest && !screen}<GuestBadge />{/if}
  </span>
</div>

<style>
  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
