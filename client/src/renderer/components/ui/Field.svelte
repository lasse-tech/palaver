<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  import { t } from "../../lib/i18n.svelte";
  import Icon from "./Icon.svelte";

  // Field: label, control (`id`), hint (`${id}-hint`), error (`${id}-error`).

  interface Props {
    id: string;
    label: string;
    hint?: string | undefined;
    /** Error text; replaces the hint. */
    error?: string | undefined;
    /** Appends "(optional)" to the label. */
    optional?: boolean;
    /** Length so far and the limit: "4/32" under the field (texts whose limit one can reach). */
    counter?: { value: number; max: number } | undefined;
    /** Saved without a button: "✓ Gespeichert" beside the label; false keeps the status region ready. */
    saved?: boolean | undefined;
    children: Snippet;
  }

  let { id, label, hint, error, optional = false, counter, saved, children }: Props = $props();
</script>

<div class={["pv-field", error && "pv-field--invalid"]}>
  {#if saved === undefined}
    <!-- Leading space inside the span. -->
    <label class="pv-field__label" for={id}
      >{label}{#if optional}<span class="pv-field__optional">{` ${t("form.optional")}`}</span>{/if}</label
    >
  {:else}
    <div class="pv-field__top">
      <label class="pv-field__label" for={id}
        >{label}{#if optional}<span class="pv-field__optional">{` ${t("form.optional")}`}</span>{/if}</label
      >
      <!-- The status region exists before it says anything. -->
      <span class="pv-field__saved" role="status"
        >{#if saved}<Icon name="check" size={14} /><span>{t("form.saved")}</span>{/if}</span
      >
    </div>
  {/if}
  {@render children()}
  {#if error}
    <span class="pv-field__error" id="{id}-error" role="alert">{error}</span>
  {:else if counter}
    <div class="pv-field__meta">
      {#if hint}<span class="pv-field__hint" id="{id}-hint">{hint}</span>{:else}<span></span>{/if}
      <span class={["pv-field__count", counter.value >= counter.max && "pv-field__count--full"]} aria-hidden="true"
        >{counter.value}/{counter.max}</span
      >
    </div>
  {:else if hint}
    <span class="pv-field__hint" id="{id}-hint">{hint}</span>
  {/if}
</div>
