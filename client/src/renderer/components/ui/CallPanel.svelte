<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";
  import Bubble from "./Bubble.svelte";
  import IconButton from "./IconButton.svelte";

  // Design system CallPanel: call controls while a text channel is open.

  interface Props {
    /** The voice channel, as "channel · server" or just its name. */
    channel: string;
    /** Sharing the screen: status "live". */
    live?: boolean;
    /** Still connecting. */
    connecting?: boolean;
    muted: boolean;
    deafened: boolean;
    /** False: no microphone button (no speak right or muted by a moderator). */
    canSpeak: boolean;
    /** No microphone found: the mic button shows off and disabled. */
    micMissing?: boolean;
    /** False in the AFK channel. */
    canHear?: boolean;
    /** Set while the own camera is on: turns it off. */
    onCameraOff?: (() => void) | undefined;
    /** Back to the call's stage. */
    onOpen: () => void;
    /** The microphone's name, for the mic button's tooltip. */
    micDevice?: string;
    /** Joined muted as last left: hint at the mic button. */
    mutedHint?: boolean;
    onMutedHintClose?: () => void;
    onToggleMute: () => void;
    onToggleDeafen: () => void;
    onLeave: () => void;
  }

  let {
    channel,
    live = false,
    connecting = false,
    muted,
    deafened,
    canSpeak,
    micMissing = false,
    canHear = true,
    onCameraOff,
    onOpen,
    micDevice = "",
    mutedHint = false,
    onMutedHintClose,
    onToggleMute,
    onToggleDeafen,
    onLeave,
  }: Props = $props();
</script>

<div class="pv-callpanel" role="group" aria-label={t("main.inVoice", { name: channel })}>
  <button type="button" class="pv-callpanel__status where" title={t("main.backToVoice")} onclick={onOpen}>
    <span class={["pv-callpanel__state", live && "live"]}>{connecting ? t("voice.connecting") : live ? t("voice.live") : t("voice.connected")}</span>
    <span class="pv-callpanel__where">{channel}</span>
  </button>
  <div class="pv-callpanel__btns">
    {#if canSpeak}
      <Bubble text={t("voice.mutedHint")} open={mutedHint} align="end" onClose={() => onMutedHintClose?.()}>
        <IconButton
          icon={muted || micMissing ? "mic-off" : "mic"}
          size="sm"
          class={muted ? "off" : ""}
          label={muted ? t("voice.unmute") : t("voice.mute")}
          detail={micDevice ? t("voice.micDevice", { device: micDevice }) : undefined}
          pressed={muted}
          disabled={micMissing}
          onclick={onToggleMute}
        />
      </Bubble>
    {/if}
    {#if canHear}
      <IconButton
        icon={deafened ? "headphones-off" : "headphones"}
        size="sm"
        class={deafened ? "off" : ""}
        label={deafened ? t("voice.undeafen") : t("voice.deafen")}
        pressed={deafened}
        onclick={onToggleDeafen}
      />
    {/if}
    {#if onCameraOff}
      <IconButton icon="video" size="sm" class="off" label={t("voice.cameraOff")} pressed onclick={onCameraOff} />
    {/if}
    <IconButton icon="phone-off" size="sm" class="leave" label={t("voice.leave")} onclick={onLeave} />
  </div>
</div>

<style>
  /* Status as a text-like button back to the stage. */
  .where {
    align-items: flex-start;
    padding: 2px var(--space-2);
    margin-left: calc(-1 * var(--space-2));
    border: 0;
    border-radius: var(--pv-radius-sm);
    background: transparent;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .where:hover {
      background: var(--bg-400);
    }
  }

  .where:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  .pv-callpanel__state {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .pv-callpanel__state.live {
    color: var(--live);
  }

  /* Muted, deafened, camera on and leave in live. */
  .pv-callpanel__btns :global(.off),
  .pv-callpanel__btns :global(.leave) {
    color: var(--live);
  }
</style>
