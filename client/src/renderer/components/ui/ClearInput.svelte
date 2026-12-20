<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { HTMLInputAttributes } from "svelte/elements";

  import { t } from "../../lib/i18n.svelte";
  import IconButton from "./IconButton.svelte";

  // Design-system ClearInput: a short text one often replaces or empties, with a clear button inside while there is
  // text. Saves without a button: onCommit on leaving the field and on Enter ("Fertig" on a phone keyboard).

  interface Props {
    id: string;
    value?: string;
    maxlength: number;
    placeholder?: string | undefined;
    autocomplete?: HTMLInputAttributes["autocomplete"];
    invalid?: boolean;
    describedby?: string | undefined;
    oninput?: (() => void) | undefined;
    /** The text is final: field left, Enter, or cleared. */
    onCommit: (value: string) => void;
  }

  let {
    id,
    value = $bindable(""),
    maxlength,
    placeholder,
    autocomplete = "off",
    invalid = false,
    describedby,
    oninput,
    onCommit,
  }: Props = $props();

  let input = $state<HTMLInputElement>();
</script>

<div class={["pv-inputwrap", value === "" && "pv-inputwrap--empty"]}>
  <input
    bind:this={input}
    {id}
    class="pv-input"
    bind:value
    {maxlength}
    {placeholder}
    {autocomplete}
    enterkeyhint="done"
    aria-invalid={invalid || undefined}
    aria-describedby={describedby}
    {oninput}
    onblur={() => {
      onCommit(value);
    }}
    onkeydown={(e) => {
      if (e.key !== "Enter" || e.isComposing) return;
      e.preventDefault();
      onCommit(value);
    }}
  />
  {#if value !== ""}
    <span class="pv-inputwrap__clear">
      <IconButton
        icon="plus"
        size="sm"
        label={t("form.clearText")}
        onclick={() => {
          value = "";
          oninput?.();
          onCommit("");
          input?.focus();
        }}
      />
    </span>
  {/if}
</div>
