// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Voice channel state on top of a LiveKit room.

import { SvelteMap } from "svelte/reactivity";
// livekit-client, lazy-loaded on first join.
import type {
  LocalVideoTrack,
  Participant,
  RemoteParticipant,
  RemoteTrack,
  RemoteTrackPublication,
  Room,
  Track as LkTrack,
  VideoTrack,
} from "livekit-client";

type LiveKit = typeof import("livekit-client");

import type { PttBinding, Settings, ShareCodec, ShareFps, ShareResolution, WatchQuality } from "../../shared/bridge";
import type { Channel, SoundEvent, VoiceJoin } from "./api";
import { setSink } from "./audio";
import { t } from "./i18n.svelte";
import { ClientError } from "./messages";
import { settings } from "./settings.svelte";
import { sounds } from "./sounds.svelte";
import { preferH264High, sentCodec, shareProfile, simulcasts } from "./share";

/** Where a join token comes from: Api for members, a guest's own call for guests. */
export interface VoiceSource {
  joinVoice(channelId: number): Promise<VoiceJoin>;
}

/** livekit.TrackSource.MICROPHONE in publish permissions (protocol enum). */
const micSource = 2;
/** livekit.TrackSource.CAMERA. */
const cameraSource = 1;
/** livekit.TrackSource.SCREEN_SHARE_AUDIO; palaverd grants it only with Speak. */
const shareAudioSource = 4;

/** LiveKit identities of guests (server: voice.Who) start with this. */
export const guestPrefix = "guest-";

export interface VoiceMember {
  /** User ID as string, or guestPrefix and guest ID (LiveKit identity). */
  identity: string;
  /** A guest without account (#170). */
  guest: boolean;
  /** Avatar version from the join token; null: no picture. */
  avatarVersion: number | null;
  name: string;
  isLocal: boolean;
  speaking: boolean;
  micOn: boolean;
  sharing: boolean;
  /** The camera is on. */
  cameraOn: boolean;
  /** Camera picture; null: off or not received yet. */
  camera: VideoTrack | null;
}

export interface ScreenShare {
  identity: string;
  name: string;
  /** Live track; only while played. */
  track: VideoTrack | null;
  /** Still frame as object URL; null until taken. */
  still: string | null;
  /** Track for taking the still once; null otherwise. */
  capture: VideoTrack | null;
  /** Share track for statistics (own always, others' while received). */
  source: VideoTrack | null;
  /** Track SID of the share; new SID, new still. */
  sid: string;
  /** Viewer pressed play. */
  playing: boolean;
  isLocal: boolean;
  /** Share has sound. */
  hasAudio: boolean;
  /** Own preview paused while Palaver is in the background; others' screens never pause. */
  paused: boolean;
}

/** Viewer's choice for one screen; defaults from settings. */
export interface WatchChoice {
  audio: boolean;
  /** Own preview: keep running in the background; always true for others' screens. */
  background: boolean;
}

function member(lk: LiveKit, p: Participant, isLocal: boolean): VoiceMember {
  const camera = p.getTrackPublication(lk.Track.Source.Camera);
  const cameraOn = camera !== undefined && !camera.isMuted;
  return {
    identity: p.identity,
    avatarVersion: p.attributes.avatar ? Number(p.attributes.avatar) : null,
    name: p.name ?? p.identity,
    guest: p.attributes.guest === "1",
    isLocal,
    speaking: p.isSpeaking && p.isMicrophoneEnabled,
    micOn: p.isMicrophoneEnabled,
    sharing: p.isScreenShareEnabled,
    cameraOn,
    camera: cameraOn ? (camera.videoTrack ?? null) : null,
  };
}

/** Screen entries equal (tracks by identity). */
function sameScreen(a: ScreenShare, b: ScreenShare): boolean {
  return (Object.keys(b) as (keyof ScreenShare)[]).every((k) => a[k] === b[k]);
}

/** Media path in use (selected ICE candidate pair). */
export interface MediaPath {
  /** "udp" or "tcp". */
  protocol: string;
  /** host, srflx, prflx or relay. */
  localType: string;
  remoteType: string;
  remoteAddress: string;
  remotePort: number | null;
  /** Round-trip time, milliseconds. */
  rttMs: number | null;
  /** Estimated send bitrate, kbit/s. */
  outgoingKbps: number | null;
}

/** Voice connection details for the server details view. */
export interface VoiceDiagnostics {
  channel: string;
  url: string;
  state: string;
  serverVersion: string;
  serverRegion: string;
  serverNode: string;
  protocolVersion: number | null;
  participants: number;
  /** null: no audio yet. */
  media: MediaPath | null;
}

type StatsRecord = Record<string, unknown>;

const str = (v: unknown): string => (typeof v === "string" ? v : "");
const num = (v: unknown): number | null => (typeof v === "number" ? v : null);

/** Selected candidate pair from a WebRTC stats report. */
function mediaPath(report: RTCStatsReport): MediaPath | null {
  const byId = (id: unknown): StatsRecord | undefined =>
    typeof id === "string" ? (report.get(id) as StatsRecord | undefined) : undefined;
  const all: StatsRecord[] = [];
  report.forEach((value: StatsRecord) => all.push(value));
  const transport = all.find((s) => s.type === "transport" && typeof s.selectedCandidatePairId === "string");
  const pair =
    byId(transport?.selectedCandidatePairId) ??
    all.find((s) => s.type === "candidate-pair" && s.nominated === true && s.state === "succeeded");
  if (!pair) return null;
  const local = byId(pair.localCandidateId);
  const remote = byId(pair.remoteCandidateId);
  const rtt = num(pair.currentRoundTripTime);
  const out = num(pair.availableOutgoingBitrate);
  return {
    protocol: str(local?.protocol ?? remote?.protocol),
    localType: str(local?.candidateType),
    remoteType: str(remote?.candidateType),
    remoteAddress: str(remote?.address ?? remote?.ip),
    remotePort: num(remote?.port),
    rttMs: rtt === null ? null : Math.round(rtt * 1000),
    // 1 Gbit/s: no estimate (Chromium).
    outgoingKbps: out === null || out >= 1e9 ? null : Math.round(out / 1000),
  };
}

/** Android: push-to-talk via the on-screen talk button. */
export const screenPtt = window.palaver.platform === "android";

/** Single voice connection with reactive state. */
export class Voice {
  channel = $state<Channel | null>(null);
  connecting = $state(false);
  members = $state<VoiceMember[]>([]);
  screens = $state<ScreenShare[]>([]);
  micOn = $state(false);
  sharing = $state(false);
  cameraOn = $state(false);
  /** The camera is starting (permission prompt, device). */
  cameraStarting = $state(false);
  /** LiveKit lets this participant publish a camera. */
  cameraAllowed = $state(true);
  /** Own camera faces away (phones): the own picture is not mirrored. */
  cameraAway = $state(false);
  /** Cameras on this device. */
  cameras = $state(0);
  /** Deafened: remote audio and microphone off. */
  deafened = $state(false);
  /** LiveKit lets this participant publish a microphone; false after a moderator's mute. */
  micAllowed = $state(true);
  /** LiveKit lets this participant publish screen-share sound (needs Speak, like the microphone). */
  shareAudioAllowed = $state(true);
  /** Microphone start error; user stays as listener. */
  micProblem = $state<unknown>(null);

  /** No microphone at all (e.g. a console without headset): the mic button is disabled instead of a banner. */
  get micMissing(): boolean {
    return this.micProblem instanceof DOMException && this.micProblem.name === "NotFoundError";
  }
  /** Palaver has the focus. */
  focused = $state(document.hasFocus());
  /** Viewer choice per sharer (identity); missing: defaults. */
  watch = $state<Record<string, WatchChoice>>({});
  /** Sharers (identity) being played. */
  playing = $state<string[]>([]);
  /** Still per sharer (null url: failed). */
  private stills = $state<Record<string, { sid: string; url: string | null }>>({});
  /** Joined muted (mic off at last leave). */
  joinedMuted = $state(false);
  /** Microphone name; "" while unknown. */
  micDevice = $state("");
  /** Push-to-talk key held. */
  pttHeld = $state(false);
  /** Global push-to-talk hook active. */
  pttGlobal = $state(false);

  /** Last applied audio settings (applyAudio). */
  private audio: Pick<
    Settings,
    "audioInput" | "audioOutput" | "videoInput" | "echoCancellation" | "noiseSuppression" | "voiceMode" | "pttKey"
  > | null = null;
  /** Removes in-window push-to-talk listeners. */
  private stopLocalPtt: (() => void) | null = null;
  /** Last push-to-talk key set up (JSON; "null": off, undefined: never). */
  private pttSetUp: string | undefined;

  /** Mic state before deafening; restored on undeafen. */
  private micBeforeDeafen = false;
  private room: Room | null = null;
  /** LiveKit URL of the current connection. */
  private url = "";
  private lk: LiveKit | null = null;
  /** Hidden container for remote <audio> elements. */
  private readonly audioSink: HTMLElement;

  constructor() {
    this.audioSink = document.createElement("div");
    this.audioSink.hidden = true;
    document.body.append(this.audioSink);
    // Track window focus for background pausing.
    const focusChanged = (): void => {
      this.focused = document.hasFocus();
      this.sync();
    };
    window.addEventListener("focus", focusChanged);
    window.addEventListener("blur", focusChanged);
    window.palaver.onPushToTalk?.((down) => {
      this.setPttHeld(down);
    });
    window.palaver.onBackground?.((hidden) => {
      void this.pauseCamera(hidden);
    });
    navigator.mediaDevices.addEventListener("devicechange", () => {
      // A headset plugged in: the mic button works again.
      if (this.micMissing) this.micProblem = null;
      void this.findMicDevice();
    });
    void this.findMicDevice();
  }

  /** Microphone name: call track, chosen, or system default. */
  private async findMicDevice(): Promise<void> {
    const lk = this.lk;
    const track = lk && this.room?.localParticipant.getTrackPublication(lk.Track.Source.Microphone)?.audioTrack;
    const inUse = track?.mediaStreamTrack.getSettings().deviceId;
    const wanted = inUse ?? (settings.current.audioInput || "default");
    try {
      const inputs = (await navigator.mediaDevices.enumerateDevices()).filter((d) => d.kind === "audioinput");
      const device = inputs.find((d) => d.deviceId === wanted) ?? inputs.find((d) => d.deviceId === "default") ?? inputs[0];
      this.micDevice = device?.label ?? "";
    } catch {
      this.micDevice = "";
    }
  }

  /** The published camera; null: off. */
  private cameraTrack: LocalVideoTrack | null = null;
  /** Turned off because the app left the screen; on again when it returns. */
  private cameraPaused = false;

  private cameraOptions(): { deviceId?: string; facingMode?: "user" | "environment"; resolution: { width: number; height: number; frameRate: number } } {
    const device = this.audio?.videoInput;
    return {
      ...(device && !this.cameraAway ? { deviceId: device } : { facingMode: this.cameraAway ? "environment" : "user" }),
      resolution: { width: 1280, height: 720, frameRate: 30 },
    };
  }

  /** Turns the own camera on or off; never on by itself when joining. */
  async toggleCamera(): Promise<void> {
    if (this.cameraOn) await this.stopCamera();
    else await this.startCamera();
  }

  private async startCamera(): Promise<void> {
    const room = this.room;
    const lk = this.lk;
    if (!room || !lk || this.cameraStarting) return;
    this.cameraStarting = true;
    let track: LocalVideoTrack | null = null;
    try {
      // A track muted by a lost device is replaced.
      await this.stopCamera();
      track = await lk.createLocalVideoTrack(this.cameraOptions());
      // Left meanwhile (permission prompt): the camera goes off again.
      if (this.room !== room) {
        track.stop();
        return;
      }
      this.cameraTrack = track;
      await room.localParticipant.publishTrack(track, { source: lk.Track.Source.Camera, videoCodec: "vp8", simulcast: true });
      const devices = await navigator.mediaDevices.enumerateDevices();
      this.cameras = devices.filter((d) => d.kind === "videoinput").length;
    } catch (err) {
      track?.stop();
      // Left while publishing: no error to show.
      if (this.room !== room) return;
      this.cameraTrack = null;
      if (err instanceof DOMException && (err.name === "NotFoundError" || err.name === "OverconstrainedError")) {
        throw new ClientError("error.noCamera");
      }
      throw err;
    } finally {
      this.cameraStarting = false;
      this.sync();
    }
  }

  /** Releases the device and unpublishes. */
  private async stopCamera(): Promise<void> {
    const track = this.cameraTrack;
    this.cameraTrack = null;
    this.cameraPaused = false;
    if (!track) return;
    track.stop();
    await this.room?.localParticipant.unpublishTrack(track);
    this.sync();
  }

  /** Phones: front or back camera. */
  async flipCamera(): Promise<void> {
    if (!this.cameraTrack) return;
    this.cameraAway = !this.cameraAway;
    await this.cameraTrack.restartTrack(this.cameraOptions());
  }

  private async pauseCamera(hidden: boolean): Promise<void> {
    try {
      if (hidden && this.cameraOn) {
        await this.stopCamera();
        this.cameraPaused = true;
      } else if (!hidden && this.cameraPaused) {
        this.cameraPaused = false;
        await this.startCamera();
      }
    } catch (err) {
      console.warn("pause camera", err);
    }
  }

  /** Push-to-talk active (key set, or Android talk button). */
  private get ptt(): boolean {
    return this.audio?.voiceMode === "ptt" && (this.audio.pttKey !== null || screenPtt);
  }

  /** Talk button held (Android: PushToTalkButton). */
  pressTalk(down: boolean): void {
    this.setPttHeld(down);
  }

  /** Applies audio settings: push-to-talk, devices, echo and noise filters. */
  async applyAudio(s: Settings): Promise<void> {
    const before = this.audio;
    this.audio = {
      audioInput: s.audioInput,
      audioOutput: s.audioOutput,
      videoInput: s.videoInput,
      echoCancellation: s.echoCancellation,
      noiseSuppression: s.noiseSuppression,
      voiceMode: s.voiceMode,
      pttKey: s.pttKey,
    };
    if (s.audioInput !== before?.audioInput) void this.findMicDevice();
    const key = this.ptt ? s.pttKey : null;
    if (JSON.stringify(key) !== this.pttSetUp) {
      this.pttSetUp = JSON.stringify(key);
      this.stopLocalPtt?.();
      this.stopLocalPtt = null;
      // Snapshot for IPC; description for the desktop shortcut dialog (Wayland).
      this.pttGlobal =
        (await window.palaver.setPushToTalk?.($state.snapshot(key), t("settings.voiceModePtt"))) ?? false;
      if (key && !this.pttGlobal) this.stopLocalPtt = listenLocally(key, (down) => {
        this.setPttHeld(down);
      });
      this.setPttHeld(false);
    }
    this.gate();
    const room = this.room;
    if (!room) return;
    if (s.audioOutput !== before?.audioOutput) this.applyOutput();
    if (this.cameraTrack && s.videoInput !== before?.videoInput) {
      this.cameraAway = false;
      await this.cameraTrack.restartTrack(this.cameraOptions());
    }
    const mic = room.localParticipant.getTrackPublication((this.lk ?? (await import("livekit-client"))).Track.Source.Microphone)
      ?.audioTrack;
    if (
      mic &&
      (s.audioInput !== before?.audioInput ||
        s.echoCancellation !== before.echoCancellation ||
        s.noiseSuppression !== before.noiseSuppression)
    ) {
      try {
        await mic.restartTrack(this.captureOptions());
      } catch (err) {
        console.warn("restart microphone", err);
      }
      this.gate();
      void this.findMicDevice();
    }
  }

  /** Microphone capture options. */
  private captureOptions(): { deviceId?: string; echoCancellation: boolean; noiseSuppression: boolean; autoGainControl: boolean } {
    const a = this.audio;
    return {
      ...(a?.audioInput ? { deviceId: a.audioInput } : {}),
      echoCancellation: a?.echoCancellation ?? true,
      noiseSuppression: a?.noiseSuppression ?? true,
      autoGainControl: true,
    };
  }

  /** Routes remote audio to the chosen output. */
  private applyOutput(): void {
    const id = this.audio?.audioOutput ?? "";
    for (const el of this.audioSink.querySelectorAll("audio")) void setSink(el, id);
  }

  private setPttHeld(down: boolean): void {
    if (down !== this.pttHeld && this.room) sounds.play(down ? "ptt-on" : "ptt-off");
    this.pttHeld = down;
    this.gate();
  }

  /** Push-to-talk: mic track stays published, silent unless the key is held. */
  private gate(): void {
    const lk = this.lk;
    const track = lk && this.room?.localParticipant.getTrackPublication(lk.Track.Source.Microphone)?.audioTrack;
    if (track) track.mediaStreamTrack.enabled = !this.ptt || this.pttHeld;
  }

  /** Viewer's choice for a sharer's screen; only the own preview pauses in the background. */
  watchFor(identity: string): WatchChoice {
    const own = this.room?.localParticipant.identity === identity;
    return (
      this.watch[identity] ?? {
        audio: settings.current.streamAudio,
        background: own ? settings.current.previewInBackground : true,
      }
    );
  }

  /** Mutes a member "for me"; stored per device. */
  async muteForMe(userId: number, muted: boolean): Promise<void> {
    const rest = settings.current.mutedUsers.filter((id) => id !== userId);
    await settings.update({ mutedUsers: muted ? [...rest, userId] : rest });
    this.sync();
  }

  /** Max receive quality for others' screens. */
  private watchQuality: WatchQuality = settings.current.watchQuality;

  /** Applies a changed quality setting to running streams. */
  setWatchQuality(quality: WatchQuality): void {
    if (quality === this.watchQuality) return;
    this.watchQuality = quality;
    this.sync();
  }

  setWatch(identity: string, change: Partial<WatchChoice>): void {
    this.watch = { ...this.watch, [identity]: { ...this.watchFor(identity), ...change } };
    this.sync();
  }

  /** Starts or stops playing a screen; stopped: unsubscribed. */
  setPlaying(identity: string, on: boolean): void {
    const others = this.playing.filter((i) => i !== identity);
    this.playing = on ? [...others, identity] : others;
    this.sync();
  }

  /** Stores a share's still (null: failed); ends its capture; drops stale frames. */
  setStill(identity: string, sid: string, frame: Blob | null): void {
    const current = this.screens.find((x) => x.identity === identity);
    if (current?.sid !== sid) return;
    this.dropStills((i) => i === identity);
    this.stills = { ...this.stills, [identity]: { sid, url: frame ? URL.createObjectURL(frame) : null } };
    this.sync();
  }

  /** Drops matching stills and frees their object URLs. */
  private dropStills(match: (identity: string) => boolean): void {
    const kept: Record<string, { sid: string; url: string | null }> = {};
    for (const [identity, still] of Object.entries(this.stills)) {
      if (!match(identity)) kept[identity] = still;
      else if (still.url) URL.revokeObjectURL(still.url);
    }
    this.stills = kept;
  }

  /** Counts joins and leaves; a join that finds it changed was cancelled by a leave or a newer join. */
  private epoch = 0;

  /** Joins a voice channel; beforeConnect runs before connecting; quiet: no join sound. */
  async join(
    api: VoiceSource,
    channel: Channel,
    canSpeak: boolean,
    beforeConnect?: (url: string) => Promise<void>,
    quiet = false,
  ): Promise<void> {
    // Switching: join sound only.
    await this.leave(null);
    const epoch = this.epoch;
    const cancelled = (): boolean => this.epoch !== epoch;
    // Join sound; mic opens after it ends (docs/sounds.md).
    const announced = quiet ? Promise.resolve() : sounds.playToEnd("voice-join");
    this.connecting = true;
    this.channel = channel;
    try {
      const { url, token } = await api.joinVoice(channel.id);
      if (cancelled()) return;
      this.url = url;
      await beforeConnect?.(url);
      if (cancelled()) return;
      const lk = (this.lk ??= await import("livekit-client"));
      if (cancelled()) return;
      const room = new lk.Room({
        // Device pixels, up to 2: a 1280 px wide screen at 1.5 (Edge on Xbox) asks for 1080p, phones stay below.
        adaptiveStream: { pixelDensity: Math.min(2, window.devicePixelRatio) },
        dynacast: true,
        audioCaptureDefaults: this.captureOptions(),
      });
      this.room = room;
      this.wire(lk, room);
      // No auto-subscribe (applyWatch).
      await room.connect(url, token, { autoSubscribe: false });
      if (cancelled()) {
        // Left while connecting: leave() has dropped the room already; make sure the connection ends.
        await room.disconnect();
        return;
      }
      // Muted by a moderator before (re)joining: no microphone.
      this.syncPermissions(room);
      this.sync();
    } catch (err) {
      // A cancelled join belongs to the leave (or the newer join) that cancelled it.
      if (cancelled()) return;
      await this.leave(null);
      throw err;
    } finally {
      if (!cancelled()) this.connecting = false;
    }
    if (canSpeak && this.micAllowed) {
      await announced;
      if (cancelled()) return;
      // Muted at last leave: stay muted, mic not opened.
      if (settings.current.micMuted) this.joinedMuted = true;
      else await this.setMic(true);
    }
  }

  private async setMic(on: boolean): Promise<void> {
    if (!this.room) return;
    try {
      await this.room.localParticipant.setMicrophoneEnabled(on);
      this.micProblem = null;
      this.gate();
      void this.findMicDevice();
    } catch (err) {
      console.error(err);
      this.micProblem = err;
    }
    this.sync();
  }

  /** Leaves the voice channel, playing event (null: none). */
  async leave(event: SoundEvent | null = "voice-leave"): Promise<void> {
    // Cancels a join that is still connecting.
    this.epoch++;
    this.connecting = false;
    await this.stopAppAudio();
    const room = this.room;
    // Leaving while sharing: share-leave if uploaded (docs/sounds.md).
    const sharing = room?.localParticipant.isScreenShareEnabled === true;
    const sound = event === "voice-leave" && sharing && sounds.loaded.has("share-leave") ? "share-leave" : event;
    // Clear first: no share-stop sound on disconnect.
    this.room = null;
    // Silence the mic at once.
    const lk = this.lk;
    const mic = lk && room?.localParticipant.getTrackPublication(lk.Track.Source.Microphone)?.audioTrack;
    if (mic) mic.mediaStreamTrack.enabled = false;
    // The camera goes off at once, not after the leave sound.
    this.cameraTrack?.stop();
    this.cameraTrack = null;
    this.cameraPaused = false;
    this.cameraOn = false;
    this.cameraAway = false;
    this.cameraAllowed = true;
    this.audioSink.replaceChildren();
    this.channel = null;
    this.joinedMuted = false;
    this.members = [];
    this.screens = [];
    this.playing = [];
    this.dropStills(() => true);
    this.micOn = false;
    this.sharing = false;
    this.deafened = false;
    this.quietSince = null;
    this.micProblem = null;
    this.micAllowed = true;
    this.shareAudioAllowed = true;
    if (!room) return;
    // Play the sound to its end, then disconnect (docs/sounds.md).
    if (sound) await sounds.playToEnd(sound);
    await room.disconnect();
  }

  async toggleMic(): Promise<void> {
    // Unmuting also undeafens.
    if (this.deafened && !this.micOn) {
      this.setDeafened(false);
    }
    const wanted = !this.micOn;
    await this.setMic(wanted);
    // Mic refused: no sound, "muted" not remembered.
    if (this.micOn !== wanted) return;
    sounds.play(this.micOn ? "unmute" : "mute");
    this.joinedMuted = false;
    void settings.update({ micMuted: !this.micOn });
  }

  async toggleDeafen(): Promise<void> {
    if (this.deafened) {
      this.setDeafened(false);
      sounds.play("undeafen");
      if (this.micBeforeDeafen) await this.setMic(true);
    } else {
      this.micBeforeDeafen = this.micOn;
      this.setDeafened(true);
      sounds.play("deafen");
      if (this.micOn) await this.setMic(false);
    }
  }

  private setDeafened(on: boolean): void {
    this.deafened = on;
    for (const el of this.audioSink.querySelectorAll("audio")) el.muted = on;
    this.trackQuiet();
  }

  /** Since when sound and mic are both off (ms); null: not. */
  private quietSince: number | null = null;

  private trackQuiet(): void {
    const quiet = this.channel !== null && this.deafened && !this.micOn;
    if (!quiet) this.quietSince = null;
    else this.quietSince ??= Date.now();
  }

  /** Seconds sound and mic have both been off (0: not now); AFK idle time. */
  quietSeconds(): number {
    return this.quietSince === null ? 0 : Math.floor((Date.now() - this.quietSince) / 1000);
  }

  /** Shares the source from window.palaver.selectScreenSource (browser: picker) with layers and optional sound. */
  async startScreenShare(
    resolution: ShareResolution,
    fps: ShareFps,
    codec: ShareCodec,
    audio: boolean,
    appPid: number | null = null,
  ): Promise<void> {
    const room = this.room;
    const lk = this.lk;
    if (!room || !lk) return;
    const local = room.localParticipant;
    if (local.getTrackPublication(lk.Track.Source.ScreenShare)) return;
    const profile = shareProfile(resolution, fps);
    // Program sound (Linux) replaces system sound.
    const withAudio = appPid === null && audio && window.palaver.canShareAudio === true && this.shareAudioAllowed;
    const preset = (l: { width: number; height: number; fps: number; bitrate: number }): InstanceType<LiveKit["VideoPreset"]> =>
      new lk.VideoPreset(l.width, l.height, l.bitrate, l.fps);
    // Capture, then publish; "Automatisch" probes codecs (sentCodec).
    const tracks = await local.createScreenTracks({
      // Raw sound, no voice processing; excludes own output where possible.
      audio: withAudio
        ? { echoCancellation: false, noiseSuppression: false, autoGainControl: false, restrictOwnAudio: true }
        : false,
      systemAudio: withAudio ? "include" : "exclude",
      contentHint: profile.hint,
      resolution: { width: profile.top.width, height: profile.top.height, frameRate: profile.top.fps },
    });
    try {
      const video = tracks.find((track) => track.kind === lk.Track.Kind.Video);
      // LiveKit asks for the resolution as "ideal" (except Safari); Chromium scales a screen capture only to "max", so
      // a 1440p screen went out at 1440p with 1080p chosen.
      await video?.mediaStreamTrack.applyConstraints({
        width: { max: profile.top.width },
        height: { max: profile.top.height },
        frameRate: { max: profile.top.fps },
      });
      // Never more than chosen: should the capture not shrink, nothing is sent.
      const size = video?.mediaStreamTrack.getSettings();
      if ((size?.width ?? 0) > profile.top.width || (size?.height ?? 0) > profile.top.height) {
        throw new ClientError("error.shareResolution");
      }
      const { codec: sent, h264High } = video
        ? await sentCodec(codec, video.mediaStreamTrack)
        : { codec: "vp8" as const, h264High: false };
      const publish = (): Promise<unknown> =>
        Promise.all(
          tracks.map((track) =>
            local.publishTrack(track, {
              screenShareEncoding: { maxBitrate: profile.top.bitrate, maxFramerate: profile.top.fps },
              videoCodec: sent,
              // Simulcast only for VP8/H.264, not VP9/AV1 (#77).
              ...(simulcasts(sent) ? { simulcast: true, screenShareSimulcastLayers: profile.layers.map(preset) } : { simulcast: false }),
            }),
          ),
        );
      await (video && h264High ? preferH264High(video.mediaStreamTrack, publish) : publish());
    } catch (err) {
      for (const track of tracks) {
        await local.unpublishTrack(track).catch(() => undefined);
        track.stop();
      }
      throw err;
    }
    this.sync();
    if (appPid !== null && this.shareAudioAllowed) await this.publishAppAudio(appPid);
    this.shareStarted(room);
  }

  /** Plays share-start once the share is fully set up (docs/sounds.md). */
  private shareStarted(room: Room): void {
    if (this.room === room) sounds.play("share-start");
  }

  /** Program sound of the screen share (Linux; appaudio.ts). */
  private appAudioTrack: MediaStreamTrack | null = null;

  /** Links a program's sound into the virtual mic and publishes it as share sound. */
  private async publishAppAudio(pid: number): Promise<void> {
    const room = this.room;
    const lk = this.lk;
    const bridge = window.palaver.appAudio;
    if (!room || !lk || !bridge) return;
    if (!(await bridge.start(pid))) throw new ClientError("error.appAudio");
    try {
      const device = await virtualMicrophone();
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: {
          deviceId: { exact: device },
          // Raw sound, no voice processing.
          echoCancellation: false,
          noiseSuppression: false,
          autoGainControl: false,
          channelCount: 2,
        },
      });
      const track = stream.getAudioTracks()[0];
      if (!track) throw new ClientError("error.appAudio");
      this.appAudioTrack = track;
      await room.localParticipant.publishTrack(track, {
        source: lk.Track.Source.ScreenShareAudio,
        dtx: false,
        red: false,
        forceStereo: true,
      });
      this.sync();
    } catch (err) {
      await this.stopAppAudio();
      throw err instanceof ClientError ? err : new ClientError("error.appAudio");
    }
  }

  private async stopAppAudio(): Promise<void> {
    const track = this.appAudioTrack;
    this.appAudioTrack = null;
    if (track) {
      await this.room?.localParticipant.unpublishTrack(track).catch((err: unknown) => {
        console.warn("unpublish app audio", err);
      });
      track.stop();
    }
    await window.palaver.appAudio?.stop();
  }

  /** Publishes an app-captured video track as screen share (Android: MediaProjection canvas). */
  async publishScreenTrack(track: MediaStreamTrack, resolution: ShareResolution, fps: ShareFps): Promise<void> {
    const room = this.room;
    const lk = this.lk;
    if (!room || !lk) {
      track.stop();
      return;
    }
    const profile = shareProfile(resolution, fps);
    track.contentHint = profile.hint;
    await room.localParticipant.publishTrack(track, {
      source: lk.Track.Source.ScreenShare,
      simulcast: false,
      screenShareEncoding: { maxBitrate: profile.top.bitrate, maxFramerate: profile.top.fps },
    });
    this.sync();
    this.shareStarted(room);
  }

  async stopScreenShare(): Promise<void> {
    await this.stopAppAudio();
    if (!this.room) return;
    await this.room.localParticipant.setScreenShareEnabled(false);
    this.sync();
  }

  /** Connection details; null outside a voice channel. */
  async diagnostics(): Promise<VoiceDiagnostics | null> {
    const room = this.room;
    const lk = this.lk;
    if (!room || !lk || !this.channel) return null;
    const info = room.serverInfo ?? {};
    // Candidate pair from any live audio track's stats.
    const mic = room.localParticipant.getTrackPublication(lk.Track.Source.Microphone)?.track;
    const remote = [...room.remoteParticipants.values()]
      .flatMap((p) => [...p.audioTrackPublications.values()])
      .find((pub) => pub.track)?.track;
    const report = await (mic ?? remote)?.getRTCStatsReport();
    return {
      channel: this.channel.name,
      url: this.url,
      state: room.state,
      serverVersion: info.version ?? "",
      serverRegion: info.region ?? "",
      serverNode: info.nodeId ?? "",
      protocolVersion: info.protocol ?? null,
      participants: room.remoteParticipants.size + 1,
      media: report ? mediaPath(report) : null,
    };
  }

  private wire(lk: LiveKit, room: Room): void {
    const { RoomEvent, Track, TrackEvent } = lk;
    const sync = (): void => {
      this.sync();
    };
    const regate = (): void => {
      if (this.room === room) this.gate();
    };
    // Channel event sounds; screen shares by source.
    const shareSound = (publication: { source: LkTrack.Source }, event: SoundEvent): void => {
      // Skip while leaving.
      if (publication.source === Track.Source.ScreenShare && this.room === room) sounds.play(event);
    };
    // Delayed stream-stop; cancelled by member-leave.
    const stopping = new SvelteMap<string, ReturnType<typeof setTimeout>>();
    const remoteShareStopped = (publication: { source: LkTrack.Source }, participant: { identity: string }): void => {
      if (publication.source !== Track.Source.ScreenShare) return;
      stopping.set(
        participant.identity,
        setTimeout(() => {
          stopping.delete(participant.identity);
          shareSound(publication, "stream-stop");
        }, 400),
      );
    };
    room
      .on(RoomEvent.ParticipantConnected, () => {
        // Skip while leaving.
        if (this.room !== room) return;
        sounds.play("member-join");
        this.sync();
      })
      .on(RoomEvent.ParticipantDisconnected, (p: { identity: string }) => {
        clearTimeout(stopping.get(p.identity));
        stopping.delete(p.identity);
        if (this.room !== room) return;
        sounds.play("member-leave");
        this.sync();
      })
      .on(RoomEvent.Reconnecting, () => {
        if (this.room !== room) return;
        sounds.play("disconnected");
      })
      .on(RoomEvent.Reconnected, () => {
        if (this.room !== room) return;
        sounds.play("reconnected");
      })
      .on(RoomEvent.LocalTrackPublished, (p) => {
        // Re-gate a restarted mic track (#76); share-start in startScreenShare.
        if (p.source === Track.Source.Microphone) p.track?.on(TrackEvent.Restarted, regate);
      })
      .on(RoomEvent.LocalTrackUnpublished, (p) => {
        shareSound(p, "share-stop");
      })
      // Others' shares: stream-start / stream-stop.
      .on(RoomEvent.TrackPublished, (p) => {
        shareSound(p, "stream-start");
      })
      .on(RoomEvent.TrackUnpublished, remoteShareStopped)
      // Speakers: members only.
      .on(RoomEvent.ActiveSpeakersChanged, () => {
        if (this.room === room) this.syncMembers(room);
      })
      // Device change: re-gate push-to-talk (#76).
      .on(RoomEvent.ActiveDeviceChanged, regate)
      .on(RoomEvent.MediaDevicesChanged, regate)
      .on(RoomEvent.ParticipantPermissionsChanged, () => {
        if (this.room === room) this.syncPermissions(room);
      })
      .on(RoomEvent.TrackMuted, sync)
      .on(RoomEvent.TrackUnmuted, sync)
      .on(RoomEvent.LocalTrackPublished, sync)
      .on(RoomEvent.LocalTrackUnpublished, sync)
      .on(RoomEvent.TrackSubscribed, (track: RemoteTrack) => {
        // Already left.
        if (this.room !== room) return;
        if (track.kind === Track.Kind.Audio) {
          const el = track.attach();
          el.muted = this.deafened;
          void setSink(el, this.audio?.audioOutput ?? "");
          this.audioSink.append(el);
        }
        this.sync();
      })
      .on(RoomEvent.TrackPublished, sync)
      .on(RoomEvent.TrackUnpublished, sync)
      .on(RoomEvent.TrackUnsubscribed, (track: RemoteTrack) => {
        for (const el of track.detach()) el.remove();
        this.sync();
      })
      .on(RoomEvent.Disconnected, () => {
        if (this.room === room) void this.leave("disconnected");
      });
  }

  /** Whether the own publish rights still include microphone and camera (empty source list: all). */
  private syncPermissions(room: Room): void {
    const p = room.localParticipant.permissions;
    const allows = (source: number): boolean =>
      !p || (p.canPublish && (p.canPublishSources.length === 0 || p.canPublishSources.includes(source)));
    this.micAllowed = allows(micSource);
    this.cameraAllowed = allows(cameraSource);
    this.shareAudioAllowed = allows(shareAudioSource);
  }

  /** Members with speaking, mic and share state. */
  private syncMembers(room: Room): void {
    const lk = this.lk;
    if (!lk) return;
    const all: [Participant, boolean][] = [
      [room.localParticipant, true],
      ...[...room.remoteParticipants.values()].map((p): [Participant, boolean] => [p, false]),
    ];
    this.members = all.map(([p, local]) => member(lk, p, local));
  }

  private sync(): void {
    const room = this.room;
    const lk = this.lk;
    if (!room || !lk) return;
    const all: [Participant, boolean][] = [
      [room.localParticipant, true],
      ...[...room.remoteParticipants.values()].map((p): [Participant, boolean] => [p, false]),
    ];
    this.syncMembers(room);
    const shares = all.flatMap(([p, local]) => {
      const publication = p.getTrackPublication(lk.Track.Source.ScreenShare);
      return publication ? [{ p, local, publication }] : [];
    });
    // Ended share: drop still and play state.
    const sidOf = (identity: string): string | undefined =>
      shares.find(({ p }) => p.identity === identity)?.publication.trackSid;
    this.dropStills((i) => sidOf(i) !== this.stills[i]?.sid);
    if (this.playing.some((i) => sidOf(i) === undefined)) this.playing = this.playing.filter((i) => sidOf(i) !== undefined);
    const next = shares.map(({ p, local, publication }): ScreenShare => {
      const track = publication.videoTrack ?? null;
      const playing = this.playing.includes(p.identity);
      const still = this.stills[p.identity];
      return {
        identity: p.identity,
        name: p.name ?? p.identity,
        sid: publication.trackSid,
        track: playing ? track : null,
        still: still?.url ?? null,
        capture: !playing && !still ? track : null,
        source: track,
        playing,
        isLocal: local,
        hasAudio: p.getTrackPublication(lk.Track.Source.ScreenShareAudio) !== undefined,
        paused: local && !this.focused && !this.watchFor(p.identity).background,
      };
    });
    // Reuse unchanged screen objects.
    const before = this.screens;
    const kept = next.map((n) => {
      const old = before.find((o) => o.identity === n.identity);
      return old && sameScreen(old, n) ? old : n;
    });
    if (kept.length !== before.length || kept.some((k, i) => k !== before[i])) this.screens = kept;
    for (const p of room.remoteParticipants.values()) {
      this.applyWatch(lk, p);
      // Muted "for me": not subscribed.
      const mic = p.getTrackPublication(lk.Track.Source.Microphone);
      if (mic?.isSubscribed) mic.setEnabled(!settings.current.mutedUsers.includes(Number(p.identity)));
    }
    this.micOn = room.localParticipant.isMicrophoneEnabled;
    this.sharing = room.localParticipant.isScreenShareEnabled;
    this.cameraOn = room.localParticipant.isCameraEnabled;
    this.trackQuiet();
    // Share ended externally: stop its sound.
    if (!this.sharing && this.appAudioTrack) void this.stopAppAudio();
  }

  /** Sets subscriptions for a sharer: video while watched, max quality, sound if wanted. */
  private applyWatch(lk: LiveKit, p: RemoteParticipant): void {
    const choice = this.watchFor(p.identity);
    const playing = this.playing.includes(p.identity);
    const subscribe = (publication: RemoteTrackPublication | undefined, want: boolean): void => {
      if (publication && publication.isDesired !== want) publication.setSubscribed(want);
    };
    // Voices and cameras always (adaptive stream sizes the cameras); screens while played, or lowest quality for the still.
    for (const publication of p.trackPublications.values()) {
      const source = publication.source;
      if (source !== lk.Track.Source.ScreenShare && source !== lk.Track.Source.ScreenShareAudio) subscribe(publication, true);
    }
    const video = p.getTrackPublication(lk.Track.Source.ScreenShare);
    subscribe(video, playing || this.stills[p.identity] === undefined);
    if (video?.isSubscribed) {
      const max = { auto: lk.VideoQuality.HIGH, high: lk.VideoQuality.HIGH, medium: lk.VideoQuality.MEDIUM, low: lk.VideoQuality.LOW };
      video.setVideoQuality(playing ? max[this.watchQuality] : lk.VideoQuality.LOW);
    }
    const audio = p.getTrackPublication(lk.Track.Source.ScreenShareAudio);
    subscribe(audio, playing);
    if (audio?.isSubscribed) audio.setEnabled(choice.audio);
  }
}

/** In-window push-to-talk (no global hook); released on blur; returns the stop function. */
function listenLocally(key: PttBinding, onChange: (down: boolean) => void): () => void {
  const mouseButton = key.kind === "mouse" ? key.button - 1 : -1; // MouseEvent.button: 3 back, 4 forward
  const onKey = (down: boolean) => (e: KeyboardEvent): void => {
    if (key.kind === "key" && e.code === key.code && !e.repeat) onChange(down);
  };
  const onMouse = (down: boolean) => (e: MouseEvent): void => {
    if (e.button === mouseButton) onChange(down);
  };
  const keydown = onKey(true);
  const keyup = onKey(false);
  const mousedown = onMouse(true);
  const mouseup = onMouse(false);
  const blur = (): void => {
    onChange(false);
  };
  window.addEventListener("keydown", keydown);
  window.addEventListener("keyup", keyup);
  window.addEventListener("mousedown", mousedown);
  window.addEventListener("mouseup", mouseup);
  window.addEventListener("blur", blur);
  return () => {
    window.removeEventListener("keydown", keydown);
    window.removeEventListener("keyup", keyup);
    window.removeEventListener("mousedown", mousedown);
    window.removeEventListener("mouseup", mouseup);
    window.removeEventListener("blur", blur);
  };
}

/** venmic's virtual microphone. */
export const virtualMicrophoneName = "vencord-screen-share";

/** Device id of the virtual microphone (appears after linking). */
async function virtualMicrophone(): Promise<string> {
  for (let i = 0; i < 15; i++) {
    const devices = await navigator.mediaDevices.enumerateDevices();
    const found = devices.find((d) => d.kind === "audioinput" && d.label.includes(virtualMicrophoneName));
    if (found) return found.deviceId;
    await new Promise((r) => setTimeout(r, 200));
  }
  throw new ClientError("error.appAudio");
}
