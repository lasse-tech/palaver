<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons";

  // SettingsDialog entry: tab (split) or row with summary (stack).

  interface Props {
    id: string;
    label: string;
    icon: IconName;
    summary: string;
    on: boolean;
    split: boolean;
    onclick: () => void;
  }

  let { id, label, icon, summary, on, split, onclick }: Props = $props();
</script>

{#if split}
  <button
    type="button"
    role="tab"
    id="settings-tab-{id}"
    data-section={id}
    class={["pv-settings__item", on && "pv-settings__item--on"]}
    aria-selected={on}
    aria-controls="settings-panel"
    tabindex={on ? 0 : -1}
    {onclick}
  >
    <Icon name={icon} size={20} />
    <span class="pv-settings__itemtext"><span class="pv-settings__label">{label}</span></span>
  </button>
{:else}
  <button type="button" data-section={id} class={["pv-settings__item", on && "pv-settings__item--on"]} {onclick}>
    <Icon name={icon} size={20} />
    <span class="pv-settings__itemtext">
      <span class="pv-settings__label">{label}</span>
      <span class="pv-settings__summary">{summary}</span>
    </span>
    <span class="pv-settings__chev"><Icon name="chevron-right" size={18} /></span>
  </button>
{/if}
