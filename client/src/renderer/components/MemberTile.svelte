<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Voice, VoiceMember } from "../lib/voice.svelte";
  import CameraTile from "./CameraTile.svelte";
  import VoiceTile from "./ui/VoiceTile.svelte";

  // A member in the call: the camera's picture while it is on, else the avatar.

  interface Props {
    voice: Voice;
    member: VoiceMember;
    avatar: string | undefined;
    onExpand: () => void;
    run: (action: () => Promise<void>) => Promise<void>;
  }

  let { voice, member: m, avatar, onExpand, run }: Props = $props();
</script>

{#if m.camera}
  <CameraTile {voice} member={m} track={m.camera} expanded={false} onToggleExpand={onExpand} {run} />
{:else}
  <VoiceTile
    name={m.name}
    {avatar}
    speaking={m.speaking}
    muted={!m.micOn}
    deafened={m.isLocal && voice.deafened}
    guest={m.guest}
  />
{/if}
