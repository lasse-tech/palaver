<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { AfkWatch } from "../lib/afk.svelte";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import { settings } from "../lib/settings.svelte";
  import type { Voice } from "../lib/voice.svelte";

  // The banners above the channel: waiting, welcome, admin mode, update, errors, AFK, microphone.

  interface Props {
    voice: Voice;
    afk: AfkWatch;
    /** Waiting for an admin. */
    pending: boolean;
    /** The landing channel's name. */
    landing: string;
    /** Just let in. */
    welcome: boolean;
    onDismissWelcome: () => void;
    /** An admin alone on the server in the member view (#111). */
    aloneAsMember: boolean;
    updateInstalled: boolean;
    error: string;
    /** A note from the minutes. */
    note: string;
    stageShown: boolean;
  }

  let {
    voice,
    afk,
    pending,
    landing,
    welcome,
    onDismissWelcome,
    aloneAsMember,
    updateInstalled,
    error,
    note,
    stageShown,
  }: Props = $props();

  /** Microphone refused in the browser's site settings. */
  const micBlockedByBrowser = $derived(
    window.palaver.platform === "web" && voice.micProblem instanceof DOMException && voice.micProblem.name === "NotAllowedError",
  );
</script>

{#if pending}
  <p class="banner info" role="status">{t("pending.banner", { channel: landing })}</p>
{:else if welcome}
  <p class="banner info with-action" role="status">
    <span>{t("pending.approved")}</span>
    <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={onDismissWelcome}>
      {t("pending.dismiss")}
    </button>
  </p>
{/if}
{#if aloneAsMember}
  <p class="banner info with-action" role="status">
    <span>{t("main.aloneAsMember")}</span>
    <button type="button" class="pv-btn pv-btn--primary pv-btn--sm" onclick={() => void settings.update({ adminMode: true })}>
      {t("main.adminModeOn")}
    </button>
  </p>
{/if}
{#if updateInstalled}
  <p class="banner info with-action" role="status">
    <span>{voice.channel ? t("update.readyCall", { channel: voice.channel.name }) : t("update.ready")}</span>
    <button type="button" class="pv-btn pv-btn--primary pv-btn--sm" onclick={() => void window.palaver.restart?.()}>
      {t("update.restart")}
    </button>
  </p>
{/if}
{#if error}<p class="banner" role="alert">{error}</p>{/if}
{#if note}<p class="banner info" role="status">{note}</p>{/if}
{#if afk.notice}
  <p class="banner info" role="status">
    {afk.notice.kind === "timeout"
      ? t("afk.timeout", { minutes: afk.timeoutMinutes })
      : t(afk.notice.kind === "moved" ? "afk.moved" : "afk.movedByModerator", { channel: afk.notice.channel })}
  </p>
{/if}
{#if afk.silent && stageShown}
  <p class="banner info" role="status">{t("afk.silent")}</p>
{/if}
{#if voice.micProblem && !voice.micMissing}
  <p class="banner" role="alert">
    {errorText(voice.micProblem)}
    {t("main.micProblem")}
    {#if micBlockedByBrowser}{t("main.micBlockedWeb")}{/if}
  </p>
{/if}

<style>
  .banner {
    margin: 0;
    padding: var(--space-2) var(--space-3);
    border: 1px solid var(--live);
    border-radius: var(--pv-radius-md);
    background: var(--bg-300);
    color: var(--fg);
    font: 400 var(--pv-ts-label) var(--pv-sans);
  }

  /* Information: neutral border. */
  .banner.info {
    border-color: var(--line-strong);
  }

  .banner.with-action {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    flex-wrap: wrap;
  }
</style>
