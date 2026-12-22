<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Role } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import Checkbox from "./ui/Checkbox.svelte";

  // Who sees a channel: everyone, or the chosen roles (view_channel denied to the default role, allowed to them).

  interface Props {
    roles: Role[];
    restricted: boolean;
    /** Roles allowed while restricted. */
    allowed: number[];
    disabled?: boolean;
    onChange: (restricted: boolean, allowed: number[]) => void;
  }

  let { roles, restricted, allowed, disabled = false, onChange }: Props = $props();
  const uid = $props.id();
  const labelId = `${uid}-label`;

  /** Admins see every channel; the default role is "everyone". */
  const choosable = $derived(roles.filter((r) => !r.is_default && !r.permissions.includes("admin")));

  function onSegKey(e: KeyboardEvent): void {
    if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(e.key)) return;
    e.preventDefault();
    onChange(!restricted, allowed);
    const target = e.currentTarget;
    if (target instanceof HTMLElement) target.querySelectorAll("button")[restricted ? 0 : 1]?.focus();
  }
</script>

<div class="visible">
  <span id={labelId}>{t("channel.visibleFor")}</span>
  <div
    class="pv-seg"
    role="radiogroup"
    tabindex="-1"
    aria-labelledby={labelId}
    onkeydown={(e) => {
      if (!disabled) onSegKey(e);
    }}
  >
    {#each [false, true] as r (r)}
      <button
        type="button"
        role="radio"
        aria-checked={restricted === r}
        tabindex={restricted === r ? 0 : -1}
        {disabled}
        class={["pv-seg__opt", restricted === r && "pv-seg__opt--on"]}
        onclick={() => {
          onChange(r, allowed);
        }}
      >
        {t(r ? "channel.visibleRoles" : "channel.visibleAll")}
      </button>
    {/each}
  </div>
  {#if restricted}
    <div class="roles">
      {#each choosable as role (role.id)}
        <Checkbox
          label={role.name}
          checked={allowed.includes(role.id)}
          {disabled}
          onchange={(on) => {
            onChange(true, on ? [...allowed, role.id] : allowed.filter((id) => id !== role.id));
          }}
        />
      {/each}
    </div>
  {/if}
</div>

<style>
  .visible {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    font: 500 var(--pv-ts-label) var(--pv-sans);
    color: var(--fg);
  }

  .pv-seg {
    align-self: flex-start;
  }

  .roles {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin-top: var(--space-1);
  }
</style>
