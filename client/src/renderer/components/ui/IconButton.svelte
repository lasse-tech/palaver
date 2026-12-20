<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { pointer } from "../../lib/pointer.svelte";
  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons";

  interface Props {
    icon: IconName;
    /** Required: becomes aria-label and tooltip. */
    label: string;
    /** A second line in the tooltip (the microphone's name). */
    detail?: string | undefined;
    /** Keyboard shortcut as shown in the tooltip ("Strg+Umschalt+M", "⇧⌘M"). */
    shortcut?: string;
    /** The same shortcut for aria-keyshortcuts ("Control+Shift+M", "Meta+Shift+M"). */
    keys?: string;
    tone?: "default" | "off" | "on" | "danger";
    pressed?: boolean;
    size?: "md" | "sm";
    disabled?: boolean;
    class?: string;
    onclick?: () => void;
  }

  let {
    icon,
    label,
    detail,
    shortcut,
    keys,
    tone = "default",
    pressed,
    size = "md",
    disabled = false,
    class: className = "",
    onclick,
  }: Props = $props();
</script>

<button
  type="button"
  class={["pv-iconbtn", size === "sm" && "pv-iconbtn--sm", tone !== "default" && `pv-iconbtn--${tone}`, className]}
  title={[shortcut && !pointer.touch ? `${label} (${shortcut})` : label, detail].filter(Boolean).join("\n")}
  aria-label={label}
  aria-pressed={pressed}
  aria-keyshortcuts={keys}
  {disabled}
  {onclick}
>
  <Icon name={icon} size={size === "sm" ? 18 : 22} />
</button>
