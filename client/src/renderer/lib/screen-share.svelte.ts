// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { ScreenSource, ShareFps, ShareResolution } from "../../shared/bridge";
import { settings } from "./settings.svelte";
import { type AudioChoice, shareProfile } from "./share";
import type { Voice } from "./voice.svelte";

type Run = (action: () => Promise<void>) => Promise<void>;

/** Starting and stopping the own screen share: the desktop picker, Android's share sheet. */
export class ScreenShare {
  /** The screen picker is open. */
  pickerOpen = $state(false);
  /** The picker's sources; null while being listed. */
  pickerSources = $state<ScreenSource[] | null>(null);
  /** Android's share sheet (#55) is open. */
  sheet = $state(false);
  phoneResolution = $state<ShareResolution>(settings.current.shareResolution === "720p" ? "720p" : "1080p");
  phoneFps = $state<ShareFps>(settings.current.shareFps === 15 ? 15 : 30);

  readonly #voice: Voice;
  readonly #run: Run;
  /** Counts listings; a late one changes nothing. */
  #listing = 0;

  constructor(voice: Voice, run: Run) {
    this.#voice = voice;
    this.#run = run;
  }

  /** Stops sharing, or opens the picker (desktop) or the share sheet (Android). */
  async toggle(): Promise<void> {
    const voice = this.#voice;
    if (voice.sharing) {
      await this.#run(async () => {
        await voice.stopScreenShare();
        await window.palaver.stopScreenCapture?.();
      });
      return;
    }
    if (window.palaver.captureScreen) {
      this.sheet = true;
      return;
    }
    // The picker opens at once and lists while open.
    const listing = ++this.#listing;
    this.pickerSources = null;
    this.pickerOpen = true;
    await this.#run(async () => {
      let sources: ScreenSource[];
      try {
        sources = await window.palaver.listScreenSources();
      } catch (err) {
        if (listing === this.#listing) this.pickerOpen = false;
        throw err;
      }
      if (listing !== this.#listing || !this.pickerOpen) return;
      // Wayland: the system dialog already picked one.
      if (sources.length === 1 && sources[0]) {
        await this.start(sources[0].id);
      } else {
        this.pickerSources = sources;
      }
    });
  }

  closePicker(): void {
    this.pickerOpen = false;
    this.pickerSources = null;
  }

  /** Shares a picked source (desktop). */
  async start(id: string, audio: AudioChoice = "none"): Promise<void> {
    this.closePicker();
    await this.#run(async () => {
      // Linux: the one program whose sound goes along.
      const appPid =
        typeof audio === "number" ? audio : audio === "window" ? ((await window.palaver.appAudio?.windowPid(id)) ?? null) : null;
      await window.palaver.selectScreenSource(id);
      await this.#voice.startScreenShare(
        settings.current.shareResolution,
        settings.current.shareFps,
        settings.current.shareCodec,
        settings.current.shareAudio,
        appPid,
      );
    });
  }

  /** Android: system consent dialog, then capture at the chosen quality (ScreenCapture.kt). */
  async startOnAndroid(): Promise<void> {
    this.sheet = false;
    const capture = window.palaver.captureScreen;
    if (!capture) return;
    const resolution = this.phoneResolution;
    const fps = this.phoneFps;
    await settings.update({ shareResolution: resolution, shareFps: fps });
    const top = shareProfile(resolution, fps).top;
    await this.#run(async () => {
      const track = await capture(
        () => {
          void this.#run(() => this.#voice.stopScreenShare());
        },
        { maxSide: top.width, fps: top.fps },
      );
      if (track) await this.#voice.publishScreenTrack(track, resolution, fps);
    });
  }
}
