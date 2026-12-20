<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Voice } from "../lib/voice.svelte";
  import CallPanel from "./ui/CallPanel.svelte";

  // The running call's CallPanel (sidebar, or above the composer on phones).

  interface Props {
    voice: Voice;
    /** "channel · server" or the channel's name. */
    channel: string;
    canSpeak: boolean;
    canHear: boolean;
    onOpen: () => void;
    onLeave: () => void;
    run: (action: () => Promise<void>) => Promise<void>;
  }

  let { voice, channel, canSpeak, canHear, onOpen, onLeave, run }: Props = $props();
</script>

<CallPanel
  {channel}
  live={voice.sharing}
  connecting={voice.connecting}
  muted={!voice.micOn}
  micDevice={voice.micDevice}
  mutedHint={voice.joinedMuted && !voice.micOn}
  onMutedHintClose={() => (voice.joinedMuted = false)}
  deafened={voice.deafened}
  {canSpeak}
  micMissing={voice.micMissing}
  {canHear}
  onCameraOff={voice.cameraOn ? () => void run(() => voice.toggleCamera()) : undefined}
  {onOpen}
  onToggleMute={() => run(() => voice.toggleMic())}
  onToggleDeafen={() => run(() => voice.toggleDeafen())}
  {onLeave}
/>
