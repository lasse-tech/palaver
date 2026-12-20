<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Details, FactArea } from "../lib/details.svelte";
  import { t } from "../lib/i18n.svelte";
  import Checkbox from "./ui/Checkbox.svelte";
  import SettingsSection from "./ui/SettingsSection.svelte";

  // Fact area: groups of name/value rows.

  interface Props {
    details: Details;
    area: FactArea;
    /** Advanced facts toggled. */
    onAdvanced?: () => void;
  }

  let { details, area, onAdvanced }: Props = $props();
</script>

{#if area === "server" && details.isAdmin}
  <SettingsSection title={t("server.advanced")} badge={t("settings.badgeAdmins")}>
    <Checkbox
      label={t("server.advancedShow")}
      checked={details.advanced}
      onchange={(on: boolean) => {
        details.advanced = on;
        onAdvanced?.();
      }}
    />
  </SettingsSection>
{/if}
{#each details.visible.filter((sec) => sec.area === area) as sec (sec.title)}
  <SettingsSection title={sec.title}>
    <dl>
      {#each sec.rows as r, i (i)}
        <dt>{r.label}</dt>
        <dd>{r.value}</dd>
      {/each}
    </dl>
  </SettingsSection>
{/each}

<style>
  dl {
    margin: 0;
    display: grid;
    grid-template-columns: minmax(140px, max-content) 1fr;
    gap: var(--space-1) var(--space-4);
    font: 400 var(--pv-ts-label) var(--pv-sans);
  }

  dt {
    color: var(--fg-muted);
  }

  /* Values: monospace, selectable, wrapping. */
  dd {
    margin: 0;
    font: 400 12px/18px var(--pv-mono);
    overflow-wrap: anywhere;
    user-select: text;
  }
</style>
