<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from "svelte";

  import { Api, ApiError, displayNameMax, type GuestInfo } from "../lib/api";
  import type { RegistrationRules } from "../lib/api-types";
  import { saveGuestToken, type GuestEntry } from "../lib/guest";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import { ScreenShare } from "../lib/screen-share.svelte";
  import { settings } from "../lib/settings.svelte";
  import { Voice } from "../lib/voice.svelte";
  import StageTiles from "./StageTiles.svelte";
  import CallBar from "./ui/CallBar.svelte";
  import Field from "./ui/Field.svelte";
  import GuestBadge from "./ui/GuestBadge.svelte";
  import LegalLinks from "./ui/LegalLinks.svelte";
  import Logo from "./ui/Logo.svelte";
  import Notice from "./ui/Notice.svelte";
  import Screen from "./ui/Screen.svelte";

  // Guest view (#170): a name, then one voice channel; no account, no text.

  interface Props {
    entry: GuestEntry;
  }

  let { entry }: Props = $props();

  /** form: name; call: in the channel; ended: left, removed or expired. */
  type Phase = "loading" | "form" | "call" | "ended";

  /** Why the guest is out: left on purpose, or the access ended. */
  type Ended = "left" | "gone" | "dropped";

  const server = window.palaver.server ?? location.origin;
  const voice = new Voice();

  let phase = $state<Phase>("loading");
  let ended = $state<Ended>("left");
  let api = $state(new Api(server));
  let guest = $state<GuestInfo | null>(null);
  /** Legal links of the server; null: unknown. */
  let rules = $state<RegistrationRules | null>(null);
  let name = $state("");
  let busy = $state(false);
  let error = $state("");
  let expanded = $state<string | null>(null);
  /** enter() runs: no voice channel yet is no ended call. */
  let joining = $state(false);

  async function run(action: () => Promise<void>): Promise<void> {
    error = "";
    try {
      await action();
    } catch (err) {
      console.error(err);
      error = errorText(err);
    }
  }

  const share = new ScreenShare(voice, run);

  /** Enters the channel with the guest session in api. */
  async function enter(): Promise<void> {
    if (!guest) return;
    phase = "call";
    joining = true;
    const channel = { ...guest.channel, position: 0, landing: false, direct: false };
    const g = api;
    await run(() => voice.join({ joinVoice: () => g.guestVoice() }, channel, guest?.speak ?? false));
    joining = false;
  }

  /** The call ended without leaving: access gone (kicked, expired) or connection lost. */
  async function out(): Promise<void> {
    try {
      await api.guestInfo();
      ended = "dropped";
    } catch (err) {
      if (!(err instanceof ApiError) || err.status !== 401) {
        ended = "dropped";
      } else {
        saveGuestToken(null);
        ended = "gone";
      }
    }
    phase = "ended";
  }

  async function join(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const code = entry.code;
    if (!code || busy) return;
    busy = true;
    error = "";
    try {
      const res = await api.joinAsGuest(code, name.trim());
      saveGuestToken(res.token);
      api = api.withToken(res.token);
      guest = res.guest;
    } catch (err) {
      error = errorText(err);
      busy = false;
      return;
    }
    busy = false;
    await enter();
  }

  async function leave(): Promise<void> {
    ended = "left";
    phase = "ended";
    await voice.leave();
    saveGuestToken(null);
    await api.leaveAsGuest().catch((err: unknown) => {
      console.warn("leave guest session", err);
    });
  }

  onMount(() => {
    new Api(server)
      .registration()
      .then((r) => {
        rules = r;
      })
      .catch(console.error);
    if (!entry.token) {
      phase = entry.code ? "form" : "ended";
      ended = "gone";
      return;
    }
    // Reload in the same tab: the guest session goes on.
    const resumed = api.withToken(entry.token);
    resumed
      .guestInfo()
      .then(async (info) => {
        api = resumed;
        guest = info;
        await enter();
      })
      .catch(() => {
        saveGuestToken(null);
        ended = "gone";
        phase = entry.code ? "form" : "ended";
      });
  });

  // Kicked, expired or connection lost while in the call.
  $effect(() => {
    if (phase === "call" && !joining && !voice.channel && !voice.connecting) void out();
  });

  // Audio settings (push-to-talk, devices) as in the app.
  $effect(() => {
    voice.applyAudio({ ...settings.current }).catch((err: unknown) => {
      console.warn("apply audio", err);
    });
  });

  const title = $derived(guest ? guest.channel.name : t("guest.heading"));
  const caption = $derived(guest ? guest.server_name : new URL(server).host);
</script>

{#snippet head()}<Logo size={28} />{/snippet}

{#if phase === "call" && guest}
  <div class="guest-call">
    <header class="top">
      <Logo size={24} />
      <span class="where">
        <span class="channel">{guest.channel.name}</span>
        <span class="server">{guest.server_name}</span>
      </span>
      <GuestBadge />
    </header>
    {#if error}<Notice tone="warning">{error}</Notice>{/if}
    <main class="stage">
      <StageTiles {voice} {run} avatarOf={() => undefined} expandedScreen={expanded} onExpand={(id: string | null) => (expanded = id)} />
    </main>
    <CallBar
      channel={guest.channel.name}
      connecting={voice.connecting}
      muted={!voice.micOn}
      micDevice={voice.micDevice}
      mutedHint={voice.joinedMuted && !voice.micOn}
      onMutedHintClose={() => (voice.joinedMuted = false)}
      deafened={voice.deafened}
      sharing={voice.sharing}
      canSpeak={guest.speak && voice.micAllowed}
      micMissing={voice.micMissing}
      canShare={guest.screen_share}
      shareSupported={guest.screen_share && window.palaver.canShareScreen !== false}
      cameraOn={voice.cameraOn}
      cameraStarting={voice.cameraStarting}
      canCamera={(guest.camera ?? false) && voice.cameraAllowed}
      cameraSupported={guest.camera === true && window.palaver.canUseCamera !== false}
      onToggleMute={() => run(() => voice.toggleMic())}
      onToggleDeafen={() => run(() => voice.toggleDeafen())}
      onToggleCamera={() => void run(() => voice.toggleCamera())}
      onToggleShare={() => void share.toggle()}
      onLeave={() => void leave()}
    />
  </div>
{:else if phase === "form"}
  <Screen {title} {caption} leading={head} onsubmit={(e: SubmitEvent) => void join(e)}>
    <Field id="guest-name" label={t("login.displayName")} hint={t("login.displayNameHint")} error={error}>
      <input
        id="guest-name"
        class="pv-input"
        bind:value={name}
        maxlength={displayNameMax}
        required
        autocomplete="nickname"
        aria-invalid={error ? "true" : undefined}
        aria-describedby={error ? "guest-name-error" : "guest-name-hint"}
      />
    </Field>
    <button class="pv-btn pv-btn--primary" type="submit" disabled={busy || name.trim() === ""}>{t("guest.join")}</button>
    {#snippet footer()}<LegalLinks {rules} />{/snippet}
  </Screen>
{:else if phase === "ended"}
  <Screen {title} {caption} leading={head}>
    <Notice tone={ended === "left" ? "info" : "warning"}>{t(`guest.ended.${ended}`)}</Notice>
    {#if ended === "dropped" && guest}
      <button class="pv-btn pv-btn--primary" type="button" onclick={() => void enter()}>{t("guest.rejoin")}</button>
    {/if}
    {#snippet footer()}<LegalLinks {rules} />{/snippet}
  </Screen>
{/if}

<style>
  .guest-call {
    display: flex;
    flex-direction: column;
    height: 100dvh;
    background: var(--bg-100);
    padding: var(--pv-inset-top) var(--pv-inset-right) var(--pv-inset-bottom) var(--pv-inset-left);
  }

  .top {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-3) var(--space-4);
    border-bottom: 1px solid var(--line);
  }

  .where {
    display: flex;
    flex-direction: column;
    min-width: 0;
    flex: 1;
  }

  .channel {
    font: 600 var(--pv-ts-title) var(--pv-sans);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .server {
    font: var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }

  .stage {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    overflow: auto;
    padding: var(--space-4);
  }

  /* Phones: two tile columns (StageTiles) need the width; 180 px each at least. */
  @media (width < 700px) {
    .top {
      padding: var(--space-2) var(--space-3);
    }

    .stage {
      padding: var(--space-2);
    }
  }
</style>
