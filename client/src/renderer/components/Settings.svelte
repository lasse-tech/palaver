<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { onDestroy, onMount, untrack } from "svelte";

  import {
    type DensitySetting,
    type MinutesView,
    type VoiceMode,
    type LanguageSetting,
    type NotifySetting,
    type ShareCodec,
    type ShareFps,
    type ShareResolution,
    shareCodecs,
    shareFpsChoices,
    shareResolutions,
    type WatchQuality,
    watchQualities,
  } from "../../shared/bridge";
  import type { Api, Me, SoundEvent, User } from "../lib/api";
  import { Details } from "../lib/details.svelte";
  import type { HeaderTemplate } from "../lib/header";
  import { percent } from "../lib/format";
  import { t } from "../lib/i18n.svelte";
  import { bindingLabel, bindingOf } from "../lib/ptt";
  import { type SettingsArea, settings } from "../lib/settings.svelte";
  import { sounds } from "../lib/sounds.svelte";
  import { screenPtt, virtualMicrophoneName, type Voice } from "../lib/voice.svelte";
  import { pointer } from "../lib/pointer.svelte";
  import * as previews from "../lib/preview";
  import * as shortcut from "../lib/shortcuts";
  import AccountArea from "./AccountArea.svelte";
  import Facts from "./Facts.svelte";
  import ProfileArea from "./ProfileArea.svelte";
  import ServerAfk from "./ServerAfk.svelte";
  import ServerAudit from "./ServerAudit.svelte";
  import ServerDogan from "./ServerDogan.svelte";
  import ServerIdentity from "./ServerIdentity.svelte";
  import ServerLog from "./ServerLog.svelte";
  import ServerSounds from "./ServerSounds.svelte";
  import Badge from "./ui/Badge.svelte";
  import Checkbox from "./ui/Checkbox.svelte";
  import Field from "./ui/Field.svelte";
  import KeyField from "./ui/KeyField.svelte";
  import Range from "./ui/Range.svelte";
  import SettingsDialog from "./ui/SettingsDialog.svelte";
  import SettingsSection from "./ui/SettingsSection.svelte";
  import SoundRow from "./ui/SoundRow.svelte";
  import ThemeSwitch from "./ui/ThemeSwitch.svelte";
  import type { IconName } from "./ui/icons";

  // Settings and server in one dialog ("Gemeinsamer Dialog mit Gruppen"); no server: own areas only.

  /** The server the app is signed in to. */
  interface Server {
    api: Api;
    /** As the app shows it (administration mode: the member's view). */
    me: Me;
    voice: Voice;
    onIconChanged: (version: number | null) => void;
    onNameChanged: (name: string) => void;
    onSubtitleChanged: (subtitle: string) => void;
    onHeaderChanged: (template: HeaderTemplate) => void;
    /** The own account: profile edited, account deleted. */
    onUserChanged: (user: User) => void;
    onAccountDeleted: () => Promise<void>;
  }

  interface Props {
    onClose: () => void;
    /** Offers "About Palaver" where the view has no other way to it. */
    onAbout?: () => void;
    /** The area to open with. */
    initialTab?: SettingsArea;
    /** Narrow: straight into that area, back closes (e.g. "Profil bearbeiten"). */
    initialDetail?: boolean;
    /** The account is an admin: offers the administration mode. */
    isAdmin?: boolean;
    server?: Server;
  }

  type Tab = SettingsArea;

  let { onClose, onAbout, initialTab = "general", initialDetail = false, isAdmin = false, server }: Props = $props();

  // Fixed server; `me` may change (administration mode).
  const initial = untrack(() => server);
  const details = new Details(
    initial ? { api: initial.api, voice: initial.voice, me: () => server?.me ?? initial.me } : null,
  );
  onMount(() => details.start());
  let copied = $state(false);

  async function copy(): Promise<void> {
    await window.palaver.copyText(details.text());
    copied = true;
  }

  const densities: { id: DensitySetting; label: "settings.densityCompact" | "settings.densityNormal" }[] = [
    { id: "compact", label: "settings.densityCompact" },
    { id: "normal", label: "settings.densityNormal" },
  ];
  const minutesViews: { id: MinutesView; label: "settings.minutesRich" | "settings.minutesSource" }[] = [
    { id: "rich", label: "settings.minutesRich" },
    { id: "source", label: "settings.minutesSource" },
  ];
  let tab = $state<Tab>(untrack(() => initialTab));

  interface Area {
    id: Tab;
    label: string;
    icon: IconName;
    /** One line of what it holds, for the narrow list. */
    summary: string;
  }

  /** The own areas, in the design system's order. */
  const mine = $derived<Area[]>([
    { id: "general", label: t("settings.tabGeneral"), icon: "sliders", summary: t("settings.summaryGeneral") },
    { id: "appearance", label: t("settings.tabAppearance"), icon: "sun", summary: t("settings.summaryAppearance") },
    { id: "audio", label: t("settings.tabAudio"), icon: "mic", summary: t("settings.summaryAudio") },
    {
      id: "sounds",
      label: t("settings.tabSounds"),
      icon: "speaker",
      summary: settings.current.sounds
        ? t("settings.summarySoundsOn", { volume: percent(settings.current.soundVolume) })
        : t("settings.summarySoundsOff"),
    },
    { id: "share", label: t("settings.screens"), icon: "screen-share", summary: t("settings.summaryShare") },
    { id: "watch", label: t("settings.tabWatch"), icon: "eye", summary: t("settings.summaryWatch") },
    { id: "advanced", label: t("settings.tabAdvanced"), icon: "menu", summary: t("settings.summaryAdvanced") },
    {
      id: "device",
      label: t("server.areaDevice"),
      icon: "monitor",
      summary: server ? t("server.summaryDevice") : t("settings.summaryDevice"),
    },
  ]);

  const serverName = $derived(details.info?.name ?? details.host);
  const serverScope = $derived(details.info ? `${details.info.name} · ${details.host}` : details.host);

  /** With a server: the own areas, the server's, the administration's (admins only; empty groups drop). */
  const groups = $derived.by(() => {
    if (!server) return undefined;
    // Dogan: owner only (docs/dogan.md).
    const dogan: Area[] = server.me.server_owner
      ? [{ id: "dogan", label: t("server.tabDogan"), icon: "users", summary: t("server.summaryDogan") }]
      : [];
    const user = server.me.user;
    return [
      {
        id: "account",
        label: t("settings.groupAccount"),
        scope: t("settings.scopeAccount", { user: user.username, server: details.host }),
        areas: [
          { id: "profile", label: t("account.areaProfile"), icon: "user", summary: t("account.summaryProfile") },
          { id: "security", label: t("account.areaSecurity"), icon: "lock", summary: t(window.palaver.scanQrCode ? "account.summarySecurityDevices" : "account.summarySecurity") },
        ] satisfies Area[],
      },
      { id: "mine", label: t("settings.groupMine"), scope: t("settings.scope"), areas: mine },
      {
        id: "server",
        label: t("settings.groupServer"),
        scope: serverScope,
        areas: [
          { id: "server", label: t("server.secServer"), icon: "server", summary: t("server.summaryServer") },
          { id: "connection", label: t("server.secConnection"), icon: "zap", summary: t("server.summaryConnection") },
          ...dogan,
        ] satisfies Area[],
      },
      {
        id: "admin",
        label: t("settings.groupAdmin"),
        scope: `${serverScope} · ${t("settings.badgeAdmins")}`,
        areas: details.isAdmin
          ? ([
              { id: "identity", label: t("server.tabIdentity"), icon: "image", summary: t("server.summaryIdentity") },
              { id: "afk", label: t("server.tabAfk"), icon: "moon", summary: t("server.summaryAfk") },
              { id: "server-sounds", label: t("server.tabSounds"), icon: "speaker", summary: t("server.summarySounds") },
              { id: "log", label: t("server.tabLog"), icon: "list", summary: t("server.summaryLog") },
              { id: "audit", label: t("server.tabAudit"), icon: "shield", summary: t("server.summaryAudit") },
            ] satisfies Area[])
          : [],
      },
    ];
  });

  /** The sounds by what they belong to; every event in exactly one group. */
  const soundGroups: { title: "settings.soundsVoice" | "settings.soundsMic" | "settings.soundsShare" | "settings.soundsMessages" | "settings.soundsCalls" | "settings.soundsApp"; events: SoundEvent[] }[] = [
    { title: "settings.soundsVoice", events: ["voice-join", "voice-leave", "member-join", "member-leave", "disconnected", "reconnected"] },
    { title: "settings.soundsMic", events: ["mute", "unmute", "deafen", "undeafen", "ptt-on", "ptt-off"] },
    { title: "settings.soundsShare", events: ["share-start", "share-stop", "share-leave", "stream-start", "stream-stop"] },
    { title: "settings.soundsMessages", events: ["message", "mention"] },
    { title: "settings.soundsCalls", events: ["call-ring", "call-dial"] },
    { title: "settings.soundsApp", events: ["server-connected", "server-disconnected", "terminated"] },
  ];

  const version = `${t("about.version")} ${window.palaver.versions.app}`;

  /** Areas that wait for the server's details. */
  const serverAreas = new Set<Tab>(["server", "connection", "device", "identity", "afk", "server-sounds"]);

  /** Mutes or unmutes an event's sound. */
  function toggleSound(event: SoundEvent, on: boolean): void {
    const rest = settings.current.mutedSounds.filter((e) => e !== event);
    void settings.update({ mutedSounds: on ? rest : [...rest, event] });
  }

  function setLanguage(e: Event & { currentTarget: HTMLSelectElement }): void {
    void settings.update({ language: e.currentTarget.value as LanguageSetting });
  }

  /** Web: the browser's notification permission. */
  let permission = $state(window.palaver.notificationPermission?.() ?? "granted");

  async function askNotifications(): Promise<void> {
    await window.palaver.requestNotifications?.();
    permission = window.palaver.notificationPermission?.() ?? "granted";
  }

  function setNotify(e: Event & { currentTarget: HTMLSelectElement }): void {
    const notify = e.currentTarget.value as NotifySetting;
    // Permission request on user action.
    if (notify !== "off") void askNotifications();
    void settings.update({ notify });
  }

  const systemAudio = window.palaver.canShareAudio === true;
  /** Linux with PipeWire: app audio of the shared window (experimental); else the problem. */
  let appAudio = $state(false);
  $effect(() => {
    const bridge = window.palaver.appAudio;
    if (!bridge) return;
    bridge.available().then(
      (s) => (appAudio = s.available),
      () => (appAudio = false),
    );
  });
  const canAudio = $derived(systemAudio || appAudio);

  function setShareResolution(e: Event & { currentTarget: HTMLSelectElement }): void {
    void settings.update({ shareResolution: e.currentTarget.value as ShareResolution });
  }

  function setShareFps(e: Event & { currentTarget: HTMLSelectElement }): void {
    void settings.update({ shareFps: Number(e.currentTarget.value) as ShareFps });
  }

  function setShareCodec(e: Event & { currentTarget: HTMLSelectElement }): void {
    void settings.update({ shareCodec: e.currentTarget.value as ShareCodec });
  }

  function setWatchQuality(e: Event & { currentTarget: HTMLSelectElement }): void {
    void settings.update({ watchQuality: e.currentTarget.value as WatchQuality });
  }

  // Close to tray: only with a tray, never on macOS.
  let hasTray = $state(false);
  $effect(() => {
    if (window.palaver.platform === "darwin") return;
    void window.palaver.trayAvailable?.().then((available) => (hasTray = available));
  });

  // Audio devices.
  let inputs = $state<MediaDeviceInfo[]>([]);
  let outputs = $state<MediaDeviceInfo[]>([]);
  let cameras = $state<MediaDeviceInfo[]>([]);
  const canChooseOutput = "setSinkId" in HTMLMediaElement.prototype;

  $effect(() => {
    const load = async (): Promise<void> => {
      const all = await navigator.mediaDevices.enumerateDevices();
      // Without the system picks "default" and "communications".
      const real = (kind: MediaDeviceKind): MediaDeviceInfo[] =>
        all.filter(
          (d) =>
            d.kind === kind &&
            d.deviceId !== "" &&
            d.deviceId !== "default" &&
            d.deviceId !== "communications" &&
            // Without the screen share's virtual microphone (appaudio.ts).
            !d.label.includes(virtualMicrophoneName),
        );
      inputs = real("audioinput");
      outputs = real("audiooutput");
      cameras = real("videoinput");
    };
    const reload = (): void => {
      void load();
    };
    reload();
    navigator.mediaDevices.addEventListener("devicechange", reload);
    return () => {
      navigator.mediaDevices.removeEventListener("devicechange", reload);
    };
  });

  const voiceModes: { id: VoiceMode; label: "settings.voiceModeVoice" | "settings.voiceModePtt" }[] = [
    { id: "voice", label: "settings.voiceModeVoice" },
    { id: "ptt", label: "settings.voiceModePtt" },
  ];

  /** Waiting for the push-to-talk key or side mouse button; Escape cancels. */
  let capturing = $state(false);

  /** Ends a running capture (null: none); also when the dialog closes. */
  let stopCapture: (() => void) | null = null;
  onDestroy(() => stopCapture?.());

  function capture(): void {
    stopCapture?.();
    capturing = true;
    const done = (): void => {
      stopCapture = null;
      capturing = false;
      window.removeEventListener("keydown", onKey, true);
      window.removeEventListener("mousedown", onMouse, true);
    };
    const take = (e: KeyboardEvent | MouseEvent): void => {
      e.preventDefault();
      e.stopPropagation();
      const b = bindingOf(e);
      if (b) void settings.update({ pttKey: b });
      done();
    };
    const onKey = (e: KeyboardEvent): void => {
      if (e.code === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        done();
        return;
      }
      if (bindingOf(e)) take(e);
    };
    const onMouse = (e: MouseEvent): void => {
      if (bindingOf(e)) take(e);
    };
    stopCapture = done;
    window.addEventListener("keydown", onKey, true);
    window.addEventListener("mousedown", onMouse, true);
  }

</script>

<SettingsDialog
  areas={groups ? undefined : mine}
  {groups}
  value={tab}
  {initialDetail}
  onchange={(id: Tab) => (tab = id)}
  {onClose}
  {onAbout}
  {version}
  scope={server ? t("settings.scopeBoth", { server: serverName }) : undefined}
  footActions={server
    ? [
        {
          id: "copy",
          label: t("server.copy"),
          icon: "copy",
          summary: copied ? t("server.copied") : t("server.copySummary"),
          onclick: () => void copy(),
        },
      ]
    : []}
>
  {#snippet content(area: Tab)}
    {#if server && serverAreas.has(area) && details.error}<p class="error" role="alert">{details.error}</p>{/if}
    {#if serverAreas.has(area) && !details.loaded}
      <div class="pv-loadarea" role="status" aria-live="polite" style:min-height="240px">
        <span class="pv-spinner pv-spinner--lg" aria-hidden="true"></span>
        <span>{t("server.loading")}</span>
      </div>
    {:else if server && area === "profile"}
      <ProfileArea api={server.api} user={server.me.user} onUserChanged={server.onUserChanged} />
    {:else if server && area === "security"}
      <AccountArea api={server.api} username={server.me.user.username} onDeleted={server.onAccountDeleted} />
    {:else if area === "server" || area === "connection" || area === "device"}
      <Facts {details} {area} onAdvanced={() => (copied = false)} />
    {:else if server && area === "identity"}
      <ServerIdentity
        api={server.api}
        {details}
        onIconChanged={server.onIconChanged}
        onNameChanged={server.onNameChanged}
        onSubtitleChanged={server.onSubtitleChanged}
        onHeaderChanged={server.onHeaderChanged}
      />
    {:else if server && area === "afk" && details.info}
      <ServerAfk
        api={server.api}
        afk={details.info.afk ?? { channel_id: null, minutes: 15 }}
      />
    {:else if server && area === "server-sounds" && details.info}
      <ServerSounds api={server.api} limits={details.info.limits} />
    {:else if server && area === "log"}
      <ServerLog api={server.api} />
    {:else if server && area === "audit"}
      <ServerAudit api={server.api} />
    {:else if server && area === "dogan"}
      <ServerDogan api={server.api} />
    {:else if area === "general"}
      <SettingsSection title={t("settings.language")}>
        <Field id="settings-language" label={t("settings.languageUi")}>
          <select id="settings-language" value={settings.current.language} onchange={setLanguage}>
            <option value="system">{t("settings.system")}</option>
            <!-- Language names stay in their own language. -->
            <option value="de" lang="de">Deutsch</option>
            <option value="en" lang="en">English</option>
          </select>
        </Field>
      </SettingsSection>
      <SettingsSection title={t("settings.notify")}>
        <Field id="settings-notify" label={t("settings.notifyWhen")}>
          <select id="settings-notify" value={settings.current.notify} onchange={setNotify}>
            <option value="mentions">{t("settings.notifyMentions")}</option>
            <option value="all">{t("settings.notifyAll")}</option>
            <option value="off">{t("settings.notifyOff")}</option>
          </select>
        </Field>
        {#if settings.current.notify !== "off" && permission === "default"}
          <div class="pv-field">
            <button type="button" class="pv-btn pv-btn--secondary allow" onclick={() => void askNotifications()}>
              {t("settings.notifyAllow")}
            </button>
          </div>
        {/if}
      </SettingsSection>
      {#if hasTray}
        <SettingsSection title={t("settings.tray")} badge={t("settings.badgeDesktop")}>
          <Checkbox
            label={t("settings.closeToTray")}
            checked={settings.current.closeToTray}
            onchange={(on: boolean) => void settings.update({ closeToTray: on })}
          />
        </SettingsSection>
      {/if}
      {#if window.palaver.currentGame}
        <SettingsSection title={t("settings.gameTitle")} badge={t("settings.badgeDesktop")}>
          <Checkbox
            label={t("settings.shareGame")}
            checked={settings.current.shareGame}
            onchange={(on: boolean) => void settings.update({ shareGame: on })}
          />
        </SettingsSection>
      {/if}
      {#if previews.canBuild()}
        <SettingsSection title={t("settings.linkPreviewsTitle")}>
          <Checkbox
            label={t("settings.linkPreviews")}
            checked={settings.current.linkPreviews}
            onchange={(on: boolean) => void settings.update({ linkPreviews: on })}
          />
        </SettingsSection>
      {/if}
      <SettingsSection title={t("settings.emoticonsTitle")}>
        <Checkbox
          label={t("settings.emoticons")}
          checked={settings.current.emoticons}
          onchange={(on: boolean) => void settings.update({ emoticons: on })}
        />
      </SettingsSection>
      {#if isAdmin}
        <SettingsSection title={t("settings.administration")} badge={t("settings.badgeAdmins")}>
          <Checkbox
            label={t("settings.adminMode")}
            checked={settings.current.adminMode}
            onchange={(on: boolean) => void settings.update({ adminMode: on })}
          />
        </SettingsSection>
      {/if}
    {:else if area === "appearance"}
      <SettingsSection title={t("settings.theme")}>
        <div class="pv-field">
          <ThemeSwitch />
          {#if !pointer.touch}
            <span class="pv-field__hint">{shortcut.label("L")}</span>
          {/if}
        </div>
      </SettingsSection>
      <SettingsSection title={t("settings.messages")}>
        <div class="pv-field">
          <span class="pv-field__label" id="density-label">{t("settings.density")}</span>
          <div class="pv-seg" role="radiogroup" aria-labelledby="density-label">
            {#each densities as d (d.id)}
              {@const on = settings.current.messageDensity === d.id}
              <button
                type="button"
                role="radio"
                aria-checked={on}
                class={["pv-seg__opt", on && "pv-seg__opt--on"]}
                onclick={() => void settings.update({ messageDensity: d.id })}
              >
                {t(d.label)}
              </button>
            {/each}
          </div>
        </div>
      </SettingsSection>
      <SettingsSection title={t("settings.minutes")}>
        <div class="pv-field">
          <span class="pv-field__label" id="minutes-view-label">{t("settings.minutesView")}</span>
          <div class="pv-seg" role="radiogroup" aria-labelledby="minutes-view-label">
            {#each minutesViews as v (v.id)}
              {@const on = settings.current.minutesView === v.id}
              <button
                type="button"
                role="radio"
                aria-checked={on}
                class={["pv-seg__opt", on && "pv-seg__opt--on"]}
                onclick={() => void settings.update({ minutesView: v.id })}
              >
                {t(v.label)}
              </button>
            {/each}
          </div>
        </div>
      </SettingsSection>
      {#if window.palaver.platform === "android"}
        <SettingsSection title={t("settings.text")} badge={t("settings.badgeAndroid")}>
          <Checkbox
            label={t("settings.followFontScale")}
            checked={settings.current.followFontScale}
            onchange={(on: boolean) => void settings.update({ followFontScale: on })}
          />
        </SettingsSection>
      {/if}
    {:else if area === "audio"}
      <SettingsSection title={t("settings.devices")}>
        <Field id="settings-microphone" label={t("settings.microphone")}>
          <select
            id="settings-microphone"
            value={settings.current.audioInput}
            onchange={(e) => void settings.update({ audioInput: e.currentTarget.value })}
          >
            <option value="">{t("settings.systemDevice")}</option>
            {#each inputs as d, i (d.deviceId)}
              <option value={d.deviceId}>{d.label || t("settings.deviceN", { n: i + 1 })}</option>
            {/each}
          </select>
        </Field>
        {#if canChooseOutput}
          <Field id="settings-output" label={t("settings.output")}>
            <select
              id="settings-output"
              value={settings.current.audioOutput}
              onchange={(e) => void settings.update({ audioOutput: e.currentTarget.value })}
            >
              <option value="">{t("settings.systemDevice")}</option>
              {#each outputs as d, i (d.deviceId)}
                <option value={d.deviceId}>{d.label || t("settings.deviceN", { n: i + 1 })}</option>
              {/each}
            </select>
          </Field>
        {/if}
        {#if window.palaver.canUseCamera !== false}
          <Field id="settings-camera" label={t("settings.camera")}>
            <select
              id="settings-camera"
              value={settings.current.videoInput}
              onchange={(e) => void settings.update({ videoInput: e.currentTarget.value })}
            >
              <option value="">{t("settings.systemDevice")}</option>
              {#each cameras as d, i (d.deviceId)}
                <option value={d.deviceId}>{d.label || t("settings.deviceN", { n: i + 1 })}</option>
              {/each}
            </select>
          </Field>
        {/if}
      </SettingsSection>
      <SettingsSection title={t("settings.voiceMode")}>
        <div class="pv-field">
          <span class="pv-field__label" id="voice-mode-label">{t("settings.transmission")}</span>
          <div class="pv-seg" role="radiogroup" aria-labelledby="voice-mode-label">
            {#each voiceModes as m (m.id)}
              {@const on = settings.current.voiceMode === m.id}
              <button
                type="button"
                role="radio"
                aria-checked={on}
                class={["pv-seg__opt", on && "pv-seg__opt--on"]}
                onclick={() => void settings.update({ voiceMode: m.id })}
              >
                {t(m.label)}
              </button>
            {/each}
          </div>
        </div>
        {#if settings.current.voiceMode === "ptt" && !screenPtt}
          <div class="pv-field">
            <span class="pv-field__label">{t("settings.pttKey")}</span>
            <KeyField
              value={settings.current.pttKey ? bindingLabel(settings.current.pttKey) : null}
              recording={capturing}
              onRecord={capture}
            />
          </div>
        {/if}
      </SettingsSection>
      <SettingsSection title={t("settings.processing")}>
        <Checkbox
          label={t("settings.noiseSuppression")}
          checked={settings.current.noiseSuppression}
          onchange={(on: boolean) => void settings.update({ noiseSuppression: on })}
        />
        <Checkbox
          label={t("settings.echoCancellation")}
          checked={settings.current.echoCancellation}
          onchange={(on: boolean) => void settings.update({ echoCancellation: on })}
        />
      </SettingsSection>
    {:else if area === "sounds"}
      <SettingsSection title={t("settings.tabSounds")}>
        <Checkbox
          label={t("settings.sounds")}
          checked={settings.current.sounds}
          onchange={(on: boolean) => void settings.update({ sounds: on })}
        />
        <Range
          label={t("settings.soundVolume")}
          value={settings.current.soundVolume}
          step={5}
          disabled={!settings.current.sounds}
          onchange={(v: number) => void settings.update({ soundVolume: v })}
        />
      </SettingsSection>
      {#each soundGroups as group (group.title)}
        <SettingsSection title={t(group.title)}>
          {#each group.events as e (e)}
            {@const uploaded = sounds.loaded.has(e)}
            <SoundRow
              label={t(`sound.${e}`)}
              checked={uploaded && !settings.current.mutedSounds.includes(e)}
              disabled={!settings.current.sounds || !uploaded}
              onchange={(on: boolean) => {
                toggleSound(e, on);
              }}
              onPlay={uploaded
                ? () => {
                    sounds.preview(e);
                  }
                : undefined}
            />
          {/each}
        </SettingsSection>
      {/each}
    {:else if area === "share"}
      <SettingsSection title={t("settings.quality")}>
        <Field id="settings-share-resolution" label={t("share.resolution")}>
          <select id="settings-share-resolution" value={settings.current.shareResolution} onchange={setShareResolution}>
            {#each shareResolutions as r (r)}<option value={r}>{t(`share.resolution.${r}`)}</option>{/each}
          </select>
        </Field>
        <Field id="settings-share-fps" label={t("share.fps")}>
          <select id="settings-share-fps" value={String(settings.current.shareFps)} onchange={setShareFps}>
            {#each shareFpsChoices as f (f)}<option value={String(f)}>{t(`share.fps.${String(f) as "15" | "30" | "60"}`)}</option>{/each}
          </select>
        </Field>
      </SettingsSection>
      <SettingsSection title={t("share.appAudio")} badge={appAudio ? t("settings.badgeLinux") : undefined}>
        <Checkbox
          label={appAudio ? t("share.audioWindow") : t("share.audio")}
          checked={canAudio && settings.current.shareAudio}
          disabled={!canAudio}
          onchange={(on: boolean) => void settings.update({ shareAudio: on })}
        >
          {#snippet after()}{#if appAudio}<Badge tone="brass">{t("common.experimental")}</Badge>{/if}{/snippet}
        </Checkbox>
      </SettingsSection>
      <SettingsSection title={t("settings.preview")}>
        <Checkbox
          label={t("share.previewBackground")}
          checked={settings.current.previewInBackground}
          onchange={(on: boolean) => void settings.update({ previewInBackground: on })}
        />
      </SettingsSection>
      {#if window.palaver.platform !== "android"}
        <SettingsSection title={t("settings.codec")} badge={t("common.experimental")}>
          <Field id="settings-share-codec" label={t("share.codec")}>
            <select id="settings-share-codec" value={settings.current.shareCodec} onchange={setShareCodec}>
              {#each shareCodecs as c (c)}<option value={c}>{t(`share.codec.${c}`)}</option>{/each}
            </select>
          </Field>
        </SettingsSection>
      {/if}
    {:else if area === "advanced"}
      <SettingsSection title={t("settings.debugging")}>
        <Checkbox
          label={t("share.stats")}
          checked={settings.current.shareStats}
          onchange={(on: boolean) => void settings.update({ shareStats: on })}
        />
      </SettingsSection>
    {:else if area === "watch"}
      <SettingsSection title={t("settings.quality")}>
        <Field id="settings-watch-quality" label={t("stream.qualityDefault")}>
          <select id="settings-watch-quality" value={settings.current.watchQuality} onchange={setWatchQuality}>
            {#each watchQualities as q (q)}<option value={q}>{t(`stream.quality.${q}`)}</option>{/each}
          </select>
        </Field>
      </SettingsSection>
      <SettingsSection title={t("settings.behaviour")}>
        <Checkbox
          label={t("stream.audioDefault")}
          checked={settings.current.streamAudio}
          onchange={(on: boolean) => void settings.update({ streamAudio: on })}
        />
      </SettingsSection>
    {/if}
  {/snippet}
</SettingsDialog>

<style>
  .allow {
    align-self: flex-start;
  }
</style>
