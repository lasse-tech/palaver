// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import { type NotificationAction, type NotificationTarget, pendingTarget } from "../../shared/bridge";
import type { Channel } from "./api";
import type { MainContext } from "./main-context";
import { postQuickReply } from "./quickreply";
import type { ScreenShare } from "./screen-share.svelte";
import { settings } from "./settings.svelte";
import type { Voice } from "./voice.svelte";

export interface PlatformTargets {
  voice: Voice;
  share: ScreenShare;
  /** This server is shown: it answers the tray's status (several servers, #135). */
  shown: () => boolean;
  /** Shows this server (a notification of it was tapped). */
  activate: () => void;
  leave: () => Promise<void>;
  /** The own mic may be used in the call (permission in its channel, not server-muted). */
  canSpeak: () => boolean;
  /** Opens a notification's text channel. */
  openChannel: (id: number) => void;
  /** Opens the queue of waiting accounts (admins). */
  openPending: () => void;
  markRead: (c: Channel) => Promise<void>;
}

let launch: Promise<NotificationTarget | null> | undefined;

/** The notification that started the app; taken once, for every server's view. */
function launchTarget(): Promise<NotificationTarget | null> {
  launch ??= window.palaver.takeOpenChannel?.() ?? Promise.resolve(null);
  return launch;
}

/** A message notification's button: reply, or mark as read; the notification goes. */
async function notificationAction(ctx: MainContext, a: PlatformTargets, action: NotificationAction): Promise<void> {
  if (action.server !== ctx.api.server) return;
  const c = ctx.channels.find((ch) => ch.id === action.channel);
  if (!c) return;
  if (action.kind === "reply") {
    if (!ctx.canIn(c, "send_messages")) return;
    await postQuickReply(ctx.api, c, ctx.me.user.id, ctx.members, action.text);
  } else {
    await a.markRead(c);
  }
  await window.palaver.clearNotification?.({ server: ctx.api.server, channel: c.id });
}

/** Tray menu (desktop; "show" and "quit" stay in the main process) and notification taps (Android); returns the stop. */
export function listenPlatform(ctx: MainContext, a: PlatformTargets): () => void {
  const p = window.palaver;
  const voice = a.voice;
  const run = ctx.run;
  const offTray = p.onTrayAction?.((action) => {
    // Status: once, from the shown server; call actions: the server with the call.
    if (action.kind === "status" ? !a.shown() : !voice.channel) return;
    switch (action.kind) {
      case "status":
        void settings.update({ status: action.status });
        break;
      case "mute":
        if (!a.canSpeak() || voice.micMissing) break;
        void run(() => voice.toggleMic());
        break;
      case "deafen":
        void run(() => voice.toggleDeafen());
        break;
      case "leave":
        void a.leave();
        break;
      default:
        break;
    }
  });
  // Taps and buttons name their server: only that server's view answers.
  const open = (target: NotificationTarget | null): void => {
    if (target?.server !== ctx.api.server) return;
    a.activate();
    if (target.channel === pendingTarget) a.openPending();
    else a.openChannel(target.channel);
  };
  const offOpen = p.onOpenChannel?.(open);
  const offNotification = p.onNotificationAction?.((action) => {
    void notificationAction(ctx, a, action).catch((err: unknown) => {
      console.warn("notification action", err);
    });
  });
  const offCall = p.onCallAction?.((action) => {
    if (!voice.channel) return;
    if (action === "mute") void run(() => voice.toggleMic());
    else if (action === "stopShare") {
      if (voice.sharing) void a.share.toggle();
    } else void a.leave();
  });
  void launchTarget().then(open);
  // Notification permission (Android 13+), unless notifications are off.
  if (settings.current.notify !== "off") void p.requestNotifications?.();
  return () => {
    offTray?.();
    offOpen?.();
    offCall?.();
    offNotification?.();
  };
}
