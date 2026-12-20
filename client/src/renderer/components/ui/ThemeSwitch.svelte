<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { ThemeSetting } from "../../../shared/bridge";
  import { t } from "../../lib/i18n.svelte";
  import { settings } from "../../lib/settings.svelte";

  interface Props {
    /** Small select. */
    compact?: boolean;
  }

  let { compact = false }: Props = $props();

  // Design system ThemeSwitch: select with five themes, fixed order.
  const options = $derived<{ id: ThemeSetting; label: string }[]>([
    { id: "dark", label: t("settings.dark") },
    { id: "light", label: t("settings.light") },
    { id: "office", label: t("settings.office") },
    { id: "neon", label: t("settings.neon") },
    { id: "system", label: t("settings.themeSystem") },
  ]);

  function pick(e: Event & { currentTarget: HTMLSelectElement }): void {
    const id = options.find((o) => o.id === e.currentTarget.value)?.id;
    if (id) void settings.update({ theme: id });
  }
</script>

<select
  class={["pv-select", "pv-themeswitch", compact && "pv-select--sm pv-themeswitch--compact"]}
  aria-label={t("settings.theme")}
  title={compact ? t("settings.theme") : undefined}
  value={settings.current.theme}
  onchange={pick}
>
  {#each options as o (o.id)}
    <option value={o.id}>{o.label}</option>
  {/each}
</select>
