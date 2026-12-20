<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Shows or hides the member list (desktop; phones open it from the top bar). -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import IconButton from "./ui/IconButton.svelte";

  interface Props {
    hidden: boolean;
    onToggle: () => void;
  }

  let { hidden, onToggle }: Props = $props();
</script>

<span class="members-toggle">
  <IconButton
    icon="users"
    size="sm"
    label={hidden ? t("main.membersShow") : t("main.membersHide")}
    pressed={!hidden}
    onclick={onToggle}
  />
</span>

<style>
  .members-toggle {
    display: flex;
  }

  /* Hidden in narrow windows. */
  @media (width < 1100px) {
    .members-toggle {
      display: none;
    }
  }
</style>
