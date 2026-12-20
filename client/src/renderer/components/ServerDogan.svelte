<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from "svelte";

  import type { Api, DoganInfo, DoganShare } from "../lib/api";
  import { doganConsentText, doganListingText, outpostsUrl } from "../lib/dogan";
  import { dateTime } from "../lib/format";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import DoganConsent from "./DoganConsent.svelte";
  import DoganListing from "./DoganListing.svelte";
  import Checkbox from "./ui/Checkbox.svelte";
  import Notice from "./ui/Notice.svelte";
  import SettingsSection from "./ui/SettingsSection.svelte";

  // Owner's Dogan settings (docs/dogan.md).

  interface Props {
    api: Api;
  }

  let { api }: Props = $props();

  let info = $state<DoganInfo | null>(null);
  let error = $state("");
  let busy = $state(false);
  /** Switch-off confirmation open. */
  let confirming = $state(false);
  /** Consent dialog open. */
  let consenting = $state(false);
  /** Listing consent dialog open. */
  let listing = $state(false);
  let listError = $state("");

  /** Removes the server from the public list. */
  /** Counts failed changes: remounts the checkboxes so they show the stored state again. */
  let failures = $state(0);

  async function unlist(): Promise<void> {
    busy = true;
    listError = "";
    try {
      info = await api.setDoganListing(false, doganListingText);
    } catch (err) {
      listError = errorText(err);
      failures++;
    } finally {
      busy = false;
    }
  }
  /** Releases or withholds one live count. */
  async function share(key: keyof DoganShare, value: boolean): Promise<void> {
    if (!info) return;
    busy = true;
    listError = "";
    try {
      info = await api.setDoganShare({ ...info.share, [key]: value });
    } catch (err) {
      listError = errorText(err);
      failures++;
    } finally {
      busy = false;
    }
  }

  const shareKeys = ["accounts", "online", "voice", "streams"] as const;
  const shareLabel = {
    accounts: "dogan.shareAccounts",
    online: "dogan.shareOnline",
    voice: "dogan.shareVoice",
    streams: "dogan.shareStreams",
  } as const;

  /** Switch-off result: deletion confirmed or not. */
  let result = $state<"deleted" | "pending" | null>(null);

  const on = $derived(
    info !== null && ["joining", "reporting", "failing", "no_address"].includes(info.state),
  );

  async function load(): Promise<void> {
    try {
      info = await api.dogan();
      error = "";
    } catch (err) {
      error = errorText(err);
    }
  }

  onMount(() => {
    void load();
    // Poll while joining or leaving.
    const timer = setInterval(() => {
      if (info && ["joining", "failing", "leaving"].includes(info.state)) void load();
    }, 3000);
    return () => {
      clearInterval(timer);
    };
  });

  /** Switches off after the owner confirmed. */
  async function stop(): Promise<void> {
    busy = true;
    error = "";
    result = null;
    try {
      const next = await api.setDogan(false, doganConsentText, api.server);
      info = next;
      confirming = false;
      result = next.deleted ? "deleted" : "pending";
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<SettingsSection title={t("dogan.secTitle")} description={t("dogan.secDesc")}>
  {#if info && !info.available}
    <p class="hint">{t("dogan.state.off")}</p>
  {:else if info}
    <!-- Rebuilt from the real state when a dialog opens or closes. -->
    {#key [confirming, consenting]}
      <Checkbox
        label={t("dogan.switch")}
        checked={on}
        disabled={busy || confirming || consenting || info.state === "leaving"}
        onchange={(checked: boolean) => {
          result = null;
          if (checked) consenting = true;
          else confirming = true;
        }}
      />
    {/key}
    {#if confirming}
      <Notice tone="warning">
        <strong>{t("dogan.confirmTitle")}</strong>
        {t("dogan.confirmText")}
        {#if info.listed}{t("dogan.confirmListed")}{/if}
      </Notice>
      <div class="buttons">
        <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={() => (confirming = false)}>
          {t("common.cancel")}
        </button>
        <button type="button" class="pv-btn pv-btn--danger" disabled={busy} onclick={() => void stop()}>
          {t("dogan.confirmButton")}
        </button>
      </div>
    {/if}
    {#if result}
      <Notice>{t(result === "deleted" ? "dogan.deleted" : "dogan.deletePending")}</Notice>
    {/if}
    <dl>
      <dt>{t("dogan.status")}</dt>
      <dd>{t(`dogan.state.${info.state}`)}</dd>
      {#if info.consent_at}
        <dt>{t("dogan.decidedAt")}</dt>
        <dd>{dateTime(info.consent_at)}</dd>
      {/if}
      {#if info.public_url}
        <dt>{t("dogan.address")}</dt>
        <dd>{info.public_url}</dd>
      {/if}
      {#if info.dogan_url}
        <dt>{t("dogan.service")}</dt>
        <dd>{info.dogan_url}</dd>
      {/if}
    </dl>
    {#if info.configured}<p class="hint">{t("dogan.configured")}</p>{/if}
    <p class="hint">
      <button type="button" class="linklike" onclick={() => void window.palaver.openExternal(t("dogan.privacyUrl"))}>
        {t("dogan.privacy")}
      </button>
    </p>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</SettingsSection>
{#if info?.available}
  <SettingsSection title={t("dogan.listSecTitle")} description={t("dogan.listSecDesc")}>
    {#key `${String(listing)}:${String(failures)}`}
      <Checkbox
        label={t("dogan.listSwitch")}
        hint={on ? undefined : t("dogan.listNeedsDogan")}
        checked={info.listed}
        disabled={busy || listing || confirming || (!on && !info.listed)}
        onchange={(checked: boolean) => {
          if (checked) listing = true;
          else void unlist();
        }}
      />
    {/key}
    {#if info.listed && info.listed_at}
      <dl>
        <dt>{t("dogan.listSince")}</dt>
        <dd>{dateTime(info.listed_at)}</dd>
      </dl>
    {/if}
    <fieldset class="share">
      <legend>{t("dogan.shareTitle")}</legend>
      {#each shareKeys as key (key)}
        {#key `${String(info.share[key])}:${String(failures)}`}
          <Checkbox
            label={t(shareLabel[key])}
            checked={info.share[key]}
            disabled={busy || !on}
            onchange={(checked: boolean) => void share(key, checked)}
          />
        {/key}
      {/each}
      <p class="hint">{t("dogan.shareHint")}</p>
    </fieldset>
    <p class="hint">
      <button type="button" class="linklike" onclick={() => void window.palaver.openExternal(outpostsUrl)}>
        {t("dogan.listView")}
      </button>
    </p>
    {#if listError}<p class="error" role="alert">{listError}</p>{/if}
  </SettingsSection>
{/if}
{#if listing}
  <DoganListing {api} onDecided={(next: DoganInfo) => (info = next)} onClose={() => (listing = false)} />
{/if}
{#if consenting}
  <DoganConsent
    {api}
    enabling
    onDecided={(next: DoganInfo) => (info = next)}
    onClose={() => (consenting = false)}
  />
{/if}

<style>
  /* As in the server details. */
  dl {
    margin: 0;
    display: grid;
    grid-template-columns: minmax(140px, max-content) 1fr;
    gap: var(--space-1) var(--space-4);
    font: 400 var(--pv-ts-label) var(--pv-sans);
  }

  dt {
    color: var(--fg-muted);
  }

  dd {
    margin: 0;
    font: 400 12px/18px var(--pv-mono);
    overflow-wrap: anywhere;
    user-select: text;
  }

  .hint {
    margin: 0;
  }

  /* Released figures, indented under the list switch. */
  .share {
    margin: 0;
    padding: 0 0 0 var(--space-6);
    border: 0;
    display: grid;
    gap: var(--space-2);
  }

  legend {
    padding: 0 0 var(--space-2);
    font: 600 var(--pv-ts-label) var(--pv-sans);
    color: var(--fg-muted);
  }

  .buttons {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--space-2);
  }
</style>
