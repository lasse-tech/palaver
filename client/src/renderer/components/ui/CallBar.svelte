<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";
  import * as shortcut from "../../lib/shortcuts";
  import Bubble from "./Bubble.svelte";
  import EmojiText from "./EmojiText.svelte";
  import IconButton from "./IconButton.svelte";

  interface Props {
    channel: string;
    connecting: boolean;
    muted: boolean;
    deafened: boolean;
    sharing: boolean;
    canSpeak: boolean;
    /** No microphone found: the mic button shows off and disabled. */
    micMissing?: boolean;
    /** False in the AFK channel. */
    canHear?: boolean;
    canShare: boolean;
    cameraOn: boolean;
    /** Permission prompt or device starting. */
    cameraStarting: boolean;
    canCamera: boolean;
    /** False: no camera button. */
    cameraSupported?: boolean;
    /** False: no share button. */
    shareSupported?: boolean;
    /** Phones: docked at the bottom edge. */
    dock?: boolean;
    /** The microphone's name, for the mic button's tooltip. */
    micDevice?: string;
    /** Joined muted: hint at the mic button. */
    mutedHint?: boolean;
    onMutedHintClose?: () => void;
    onToggleMute: () => void;
    onToggleDeafen: () => void;
    onToggleShare: () => void;
    onToggleCamera: () => void;
    /** Unset: no settings button (guests, #170). */
    onSettings?: () => void;
    onLeave: () => void;
  }

  let {
    channel,
    connecting,
    muted,
    deafened,
    sharing,
    canSpeak,
    micMissing = false,
    canHear = true,
    canShare,
    cameraOn,
    cameraStarting,
    canCamera,
    cameraSupported = true,
    shareSupported = true,
    dock = false,
    micDevice = "",
    mutedHint = false,
    onMutedHintClose,
    onToggleMute,
    onToggleDeafen,
    onToggleShare,
    onToggleCamera,
    onSettings,
    onLeave,
  }: Props = $props();

  const status = $derived(connecting ? t("voice.connecting") : sharing ? t("voice.live") : t("voice.connected"));
</script>

<!-- Fixed order: mic, headphones, camera, share, settings | leave; unusable ones disabled. -->
<div class={["pv-callbar", dock && "pv-callbar--dock"]} role="toolbar" aria-label={t("voice.controls")}>
  <div class="pv-callbar__status" aria-live="polite">
    <span class="pv-callbar__state" class:live={sharing}>{status}</span>
    <span class="pv-callbar__where"><EmojiText text={channel} /></span>
  </div>
  <span class="pv-callbar__sep"></span>
  <Bubble text={t("voice.mutedHint")} open={mutedHint} onClose={() => onMutedHintClose?.()}>
    <IconButton
      icon={muted || micMissing ? "mic-off" : "mic"}
      label={muted ? t("voice.unmute") : t("voice.mute")}
      detail={micDevice ? t("voice.micDevice", { device: micDevice }) : undefined}
      shortcut={shortcut.label("M")}
      keys={shortcut.aria("M")}
      pressed={muted}
      tone={muted ? "off" : "default"}
      disabled={!canSpeak || connecting || micMissing}
      onclick={onToggleMute}
    />
  </Bubble>
  <IconButton
    icon={deafened ? "headphones-off" : "headphones"}
    label={deafened ? t("voice.undeafen") : t("voice.deafen")}
    shortcut={shortcut.label("D")}
    keys={shortcut.aria("D")}
    pressed={deafened}
    tone={deafened ? "off" : "default"}
    disabled={!canHear || connecting}
    onclick={onToggleDeafen}
  />
  {#if cameraSupported}
    <IconButton
      icon={cameraOn ? "video" : "video-off"}
      label={cameraOn ? t("voice.cameraOff") : t("voice.cameraOn")}
      pressed={cameraOn}
      tone={cameraOn ? "on" : "default"}
      disabled={(!canCamera && !cameraOn) || connecting || cameraStarting}
      onclick={onToggleCamera}
    />
  {/if}
  {#if shareSupported}
    <IconButton
      icon="screen-share"
      label={sharing ? t("voice.stopShare") : t("voice.share")}
      pressed={sharing}
      tone={sharing ? "on" : "default"}
      disabled={!canShare || connecting}
      onclick={onToggleShare}
    />
  {/if}
  {#if onSettings}<IconButton icon="sliders" label={t("voice.settings")} onclick={onSettings} />{/if}
  <span class="pv-callbar__sep"></span>
  <IconButton icon="phone-off" label={t("voice.leave")} tone="danger" onclick={onLeave} />
</div>

<style>
  .live {
    color: var(--live);
  }

  .pv-callbar :global(.pv-iconbtn:disabled) {
    opacity: 0.45;
    cursor: not-allowed;
  }
</style>
