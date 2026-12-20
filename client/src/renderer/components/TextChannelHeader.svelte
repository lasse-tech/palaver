<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { MediaQuery } from "svelte/reactivity";

  import type { Channel } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import EmojiText from "./ui/EmojiText.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";

  interface Props {
    channel: Channel;
    encrypted: boolean;
    /** Narrow column: icons instead of words. */
    compact: boolean;
    /** Message-of-the-day button: show the hidden one, set a new one, or none. */
    motd: "show" | "set" | null;
    onMotd: () => void;
    end?: Snippet | undefined;
  }

  let { channel, encrypted, compact, motd, onMotd, end }: Props = $props();

  /** "end-to-end encrypted": room and text width (icon and gap: 18 px). */
  let securityWidth = $state(0);
  let securityTextWidth = $state(0);
  const securityFits = $derived(securityWidth >= securityTextWidth + 18);
  /** Phones: icons (the top bar has the name). */
  const phone = new MediaQuery("width < 700px");
</script>

<header>
  <h1 class="title-md heading">
    {#if channel.direct}<span class="at" aria-hidden="true">@</span>{:else}<Icon
        name={channel.kind === "voice" ? "speaker" : "hash"}
        size={22}
      />{/if}
    <EmojiText text={channel.name} />
  </h1>
  {#if encrypted}
    <!-- words where they fit, else "E2EE" with the words as tooltip -->
    <span class="security" bind:clientWidth={securityWidth} title={securityFits ? undefined : t("text.encrypted")}>
      <Icon name="lock" size={14} />
      <span class="measure" aria-hidden="true" bind:offsetWidth={securityTextWidth}>{t("text.encrypted")}</span>
      <span>{securityFits ? t("text.encrypted") : t("text.encryptedShort")}</span>
    </span>
  {/if}
  {#if motd}
    {@const label = motd === "show" ? t("motd.show") : t("motd.set")}
    {#if compact || phone.current}
      <span class="motd-open">
        <IconButton icon="megaphone" size="sm" {label} onclick={onMotd} />
      </span>
    {:else}
      <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm motd-open" onclick={onMotd}>
        {label}
      </button>
    {/if}
  {/if}
  {#if end}<span class="header-end">{@render end()}</span>{/if}
</header>

<style>
  /* min-height: the small button that comes and goes; the timeline stays put */
  header {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    min-height: 28px;
  }

  /* phones: the top bar names the channel */
  @media (width < 700px) {
    header > .heading {
      display: none;
    }
  }

  .heading {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .heading :global(.pv-icon) {
    flex-shrink: 0;
    color: var(--fg-muted);
  }

  .at {
    color: var(--fg-muted);
    font-weight: 500;
  }

  .security {
    position: relative;
    flex: 1 1 auto;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }

  /* measures the full words */
  .security .measure {
    position: absolute;
    visibility: hidden;
  }

  .motd-open {
    margin-left: auto;
  }

  .header-end {
    display: flex;
    margin-left: auto;
  }

  .motd-open ~ .header-end {
    margin-left: 0;
  }
</style>
