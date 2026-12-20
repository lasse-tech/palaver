// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Event sounds (docs/sounds.md), fetched once per version and kept per server; the shown server's play.
// Linux, macOS: system player (main/sounds.ts); else one running AudioContext.
// Desktop: the context stays open on the output device to keep it awake (#88).
// Android: one <audio> element per sound.

import { SvelteMap } from "svelte/reactivity";

import type { Api, SoundEvent, SoundInfo } from "./api";
import { setSink } from "./audio";
import { settings } from "./settings.svelte";

/** AudioContext.setSinkId (Chromium 110+), not yet in TypeScript's DOM types. */
type SinkContext = AudioContext & { setSinkId?: (sinkId: string) => Promise<void> };

/** Whether sounds go through the running AudioContext (desktop) or <audio> elements (Android). */
const webAudio = window.palaver.platform !== "android";

/** The system's player (Linux, macOS desktop); null: none. */
const system = window.palaver.storeSound && window.palaver.playSound ? { store: window.palaver.storeSound, play: window.palaver.playSound } : null;

/** Delay before a fresh context's first sound, in seconds. */
const warmUp = 0.4;

/** Silence around each sound for the system's player, in seconds. */
const padding = { lead: 0.1, tail: 0.15 };

/** A loaded sound: the blob URL for <audio>, the decoded audio for the context. */
interface Loaded {
  version: number;
  size: number;
  url: string;
  buffer: AudioBuffer | null;
  /** Stored with the system's player, which plays it. */
  stored: boolean;
}

/** A sound that has started. */
interface Playing {
  ended: Promise<void>;
}

class Sounds {
  /** The server whose sounds play: the one load() was last called for. */
  private server = $state("");
  /** Loaded sounds per server, by event; versions are counted per server. */
  private readonly byServer = new Map<string, SvelteMap<SoundEvent, Loaded>>();
  /** Running loads per server. */
  private readonly loads = new Map<string, Promise<void>>();
  private context: SinkContext | null = null;
  /** The output device the context plays on ("" the default). */
  private sink = "";

  /** The shared context, created on first use. */
  private output(): SinkContext {
    this.context ??= new AudioContext({ latencyHint: "interactive" });
    return this.context;
  }

  /** The shown server's loaded sounds by event. Reactive for the admin list. */
  get loaded(): SvelteMap<SoundEvent, Loaded> {
    return this.of(this.server);
  }

  private of(server: string): SvelteMap<SoundEvent, Loaded> {
    let sounds = this.byServer.get(server);
    if (!sounds) {
      sounds = new SvelteMap();
      this.byServer.set(server, sounds);
    }
    return sounds;
  }

  /** The shown server's running load, if any. */
  private get loading(): Promise<void> | undefined {
    return this.loads.get(this.server);
  }

  /** Makes api's server the one whose sounds play; fetches the list and every sound that is new or changed, drops removed ones. */
  load(api: Api): Promise<void> {
    this.server = api.server;
    // Opens the output early.
    if (webAudio) void this.route(settings.current.audioOutput);
    let running = this.loads.get(api.server);
    if (!running) {
      running = this.fetch(api).finally(() => {
        this.loads.delete(api.server);
      });
      this.loads.set(api.server, running);
    }
    return running;
  }

  private async fetch(api: Api): Promise<void> {
    const list: SoundInfo[] = await api.sounds();
    const loaded = this.of(api.server);
    for (const [event, s] of loaded) {
      if (!list.some((l) => l.event === event)) {
        URL.revokeObjectURL(s.url);
        loaded.delete(event);
      }
    }
    await Promise.all(
      list.map(async (info) => {
        if (loaded.get(info.event)?.version === info.version) return;
        const blob = await api.sound(info.event, info.version);
        let buffer: AudioBuffer | null = null;
        let stored = false;
        if (webAudio) {
          try {
            // Offline context: decodes without opening an output.
            const decoder = system ? new OfflineAudioContext(1, 1, 48000) : this.output();
            buffer = await decoder.decodeAudioData(await blob.arrayBuffer());
          } catch (err) {
            console.warn("sound", info.event, err);
            return;
          }
          if (system) stored = await system.store(api.server, info.event, info.version, wav(buffer, padding)).catch(() => false);
        }
        const old = loaded.get(info.event);
        if (old) URL.revokeObjectURL(old.url);
        loaded.set(info.event, {
          version: info.version,
          size: info.size,
          url: URL.createObjectURL(blob),
          buffer,
          stored,
        });
      }),
    );
  }

  /** Plays an event's sound if enabled; waits for a running load. */
  play(event: SoundEvent): void {
    if (!settings.current.sounds || settings.current.mutedSounds.includes(event)) return;
    if (this.loading) {
      this.loading.then(
        () => {
          this.preview(event);
        },
        () => undefined, // loading failed: no sound
      );
      return;
    }
    this.preview(event);
  }

  /** Plays an event's sound whatever the setting (the admin list's "Anhören"). */
  preview(event: SoundEvent): void {
    void this.start(event);
  }

  /** Like play(); resolves once the sound has ended. */
  async playToEnd(event: SoundEvent): Promise<void> {
    if (!settings.current.sounds || settings.current.mutedSounds.includes(event)) return;
    if (this.loading) await this.loading.catch(() => undefined);
    const playing = await this.start(event);
    if (!playing) return;
    // Timeout: sounds are at most 4 s.
    await Promise.race([playing.ended, new Promise<void>((resolve) => setTimeout(resolve, 4500))]);
  }

  /** Starts an event's sound; null if none or not playable. */
  private async start(event: SoundEvent): Promise<Playing | null> {
    const s = this.loaded.get(event);
    if (!s) return null;
    try {
      if (s.stored) return { ended: this.startSystem(this.server, event, s) };
      return s.buffer ? await this.startBuffer(s.buffer) : await this.startElement(s.url);
    } catch (err) {
      console.warn("sound", event, err);
      return null;
    }
  }

  /** Linux, macOS: system player, else the context. */
  private async startSystem(server: string, event: SoundEvent, s: Loaded): Promise<void> {
    const output = await outputLabel();
    const played =
      output !== undefined && (await system?.play(server, event, s.version, settings.current.soundVolume / 100, output));
    if (played || !s.buffer) return;
    const fallback = await this.startBuffer(s.buffer);
    await fallback.ended;
  }

  /** Moves an open context to the chosen output device. */
  follow(sink: string): void {
    if (this.context) void this.route(sink);
  }

  /** The context on an output device ("" the default), opened if needed. */
  private async route(sink: string): Promise<SinkContext> {
    const ctx = this.output();
    if (sink !== this.sink && ctx.setSinkId) {
      try {
        await ctx.setSinkId(sink);
        this.sink = sink;
      } catch (err) {
        console.warn("sound output", err);
      }
    }
    return ctx;
  }

  /** Desktop: plays decoded audio through the running context. */
  private async startBuffer(buffer: AudioBuffer): Promise<Playing> {
    const ctx = await this.route(settings.current.audioOutput);
    // Suspended until the first user gesture (web).
    if (ctx.state !== "running") await ctx.resume();
    const gain = ctx.createGain();
    gain.gain.value = settings.current.soundVolume / 100;
    gain.connect(ctx.destination);
    const source = ctx.createBufferSource();
    source.buffer = buffer;
    source.connect(gain);
    const ended = new Promise<void>((resolve) => {
      source.addEventListener("ended", () => {
        gain.disconnect();
        resolve();
      });
    });
    // Starts no earlier than warmUp.
    source.start(Math.max(ctx.currentTime, warmUp));
    return { ended };
  }

  /** Android: plays the file through a new <audio> element. */
  private async startElement(url: string): Promise<Playing> {
    const audio = new Audio(url);
    audio.volume = settings.current.soundVolume / 100;
    await setSink(audio, settings.current.audioOutput);
    const ended = new Promise<void>((resolve) => {
      audio.onended = () => {
        resolve();
      };
      audio.onerror = () => {
        resolve();
      };
    });
    await audio.play();
    return { ended };
  }

  /** Forgets every sound (sign-out). */
  clear(): void {
    for (const s of this.loaded.values()) URL.revokeObjectURL(s.url);
    this.loaded.clear();
  }
}

/** The chosen output's label; null: default, undefined: no label. */
async function outputLabel(): Promise<string | null | undefined> {
  const id = settings.current.audioOutput;
  if (id === "" || id === "default") return null;
  const devices = await navigator.mediaDevices.enumerateDevices().catch(() => []);
  const label = devices.find((d) => d.kind === "audiooutput" && d.deviceId === id)?.label;
  return label === "" ? undefined : label;
}

/** 16-bit PCM WAV of decoded audio with silence padding, in seconds. */
function wav(buffer: AudioBuffer, silence: { lead: number; tail: number }): Uint8Array {
  const channels = buffer.numberOfChannels;
  const lead = Math.round(silence.lead * buffer.sampleRate);
  const frames = lead + buffer.length + Math.round(silence.tail * buffer.sampleRate);
  const bytes = frames * channels * 2;
  const out = new DataView(new ArrayBuffer(44 + bytes));
  const text = (at: number, s: string): void => {
    for (let i = 0; i < s.length; i++) out.setUint8(at + i, s.charCodeAt(i));
  };
  text(0, "RIFF");
  out.setUint32(4, 36 + bytes, true);
  text(8, "WAVE");
  text(12, "fmt ");
  out.setUint32(16, 16, true);
  out.setUint16(20, 1, true); // PCM
  out.setUint16(22, channels, true);
  out.setUint32(24, buffer.sampleRate, true);
  out.setUint32(28, buffer.sampleRate * channels * 2, true);
  out.setUint16(32, channels * 2, true);
  out.setUint16(34, 16, true);
  text(36, "data");
  out.setUint32(40, bytes, true);
  const data = Array.from({ length: channels }, (_, c) => buffer.getChannelData(c));
  let at = 44;
  for (let i = 0; i < frames; i++) {
    for (const channel of data) {
      const v = Math.max(-1, Math.min(1, channel[i - lead] ?? 0));
      out.setInt16(at, v < 0 ? v * 0x8000 : v * 0x7fff, true);
      at += 2;
    }
  }
  return new Uint8Array(out.buffer);
}

export const sounds = new Sounds();
