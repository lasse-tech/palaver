// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { Channel } from "./api";
import { t } from "./i18n.svelte";
import type { Voice } from "./voice.svelte";

export interface CallStatusSource {
  voice: Voice;
  serverName: () => string;
  /** People in the call. */
  participants: () => number;
  /** May use the microphone in the channel. */
  canSpeak: (c: Channel) => boolean;
}

/** Mirrors the call into the ongoing call notification (Android, #16); call during component init. The tray: App. */
export function trackCallStatus(s: CallStatusSource): void {
  const voice = s.voice;
  /** Call start for the notification's clock; 0: none. */
  let callSince = 0;
  $effect(() => {
    const show = window.palaver.callState;
    if (!show) return;
    const c = voice.channel;
    if (!c || voice.connecting) {
      // Only the server whose call it was takes the notification away.
      if (!c && callSince !== 0) {
        callSince = 0;
        void show(null);
      }
      return;
    }
    if (callSince === 0) callSince = Date.now();
    const server = s.serverName();
    const count = t("voice.inChannelCount", { count: String(s.participants()) });
    const state = voice.deafened ? t("voice.deafened") : voice.micOn ? "" : t("voice.muted");
    void show({
      title: server ? `${c.name} · ${server}` : c.name,
      text: state ? `${count} · ${state}` : count,
      muteLabel: s.canSpeak(c) ? (voice.micOn ? t("voice.mute") : t("voice.unmute")) : null,
      leaveLabel: t("voice.leaveShort"),
      since: callSince,
      share: voice.sharing
        ? { title: t("voice.sharingTitle"), text: t("voice.sharingText", { channel: c.name }), stopLabel: t("voice.stopShare") }
        : null,
    });
  });
}
