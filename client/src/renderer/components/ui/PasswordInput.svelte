<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";
  import IconButton from "./IconButton.svelte";

  // Password field with show/hide toggle.

  interface Props {
    id: string;
    value?: string;
    autocomplete: "current-password" | "new-password";
    required?: boolean;
    /** Marks the value as wrong (aria-invalid). */
    invalid?: boolean;
    /** aria-describedby id. */
    describedby?: string | undefined;
  }

  let { id, value = $bindable(""), autocomplete, required = false, invalid = false, describedby }: Props = $props();

  let shown = $state(false);
</script>

<div class="pv-inputwrap">
  <input
    {id}
    class="pv-input"
    type={shown ? "text" : "password"}
    bind:value
    {autocomplete}
    {required}
    aria-invalid={invalid || undefined}
    aria-describedby={describedby}
    spellcheck="false"
    autocapitalize="none"
  />
  <IconButton
    icon={shown ? "eye-off" : "eye"}
    size="sm"
    label={shown ? t("login.hidePassword") : t("login.showPassword")}
    pressed={shown}
    onclick={() => (shown = !shown)}
  />
</div>
