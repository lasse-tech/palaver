<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";

  // Guest without account (#170), neutral Badge like BotBadge.
</script>

<span class="pv-badge pv-badge--neutral guest" title={t("guest.title")}>{t("guest.badge")}</span>

<style>
  .guest {
    flex: none;
  }
</style>
