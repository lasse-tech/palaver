<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";
  import Icon from "./Icon.svelte";

  // Push-to-talk key for phones; talks while held.

  interface Props {
    /** Talking (pttHeld). */
    active: boolean;
    onPress: () => void;
    onRelease: () => void;
  }

  let { active, onPress, onRelease }: Props = $props();

  function down(e: PointerEvent): void {
    if (e.button > 0) return;
    // Capture the pointer.
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    onPress();
  }

  function up(): void {
    if (active) onRelease();
  }

  function keydown(e: KeyboardEvent): void {
    if ((e.key === " " || e.key === "Enter") && !e.repeat) {
      e.preventDefault();
      onPress();
    }
  }

  function keyup(e: KeyboardEvent): void {
    if (e.key === " " || e.key === "Enter") up();
  }
</script>

<button
  type="button"
  class={["pv-ptt", active && "pv-ptt--on"]}
  aria-pressed={active}
  aria-label={t("voice.holdToTalk")}
  onpointerdown={down}
  onpointerup={up}
  onpointercancel={up}
  onlostpointercapture={up}
  oncontextmenu={(e) => { e.preventDefault(); }}
  onkeydown={keydown}
  onkeyup={keyup}
>
  <span class="pv-ptt__disc"><Icon name="mic" size={30} /></span>
  <span class="pv-ptt__label">{active ? t("voice.talking") : t("voice.holdToTalk")}</span>
</button>
