<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { RegistrationRules } from "../../lib/api-types";
  import { t } from "../../lib/i18n.svelte";

  // Design system legal links: privacy policy and legal notice; open in the system browser.

  interface Props {
    /** Rules of the server, with its own addresses; those missing lead to palaver.social. */
    rules: RegistrationRules | null;
  }

  let { rules }: Props = $props();

  const privacy = $derived(rules?.privacy_url ?? t("about.privacyUrl"));
  const imprint = $derived(rules?.imprint_url ?? t("legal.imprintUrl"));

  function open(e: MouseEvent, url: string): void {
    e.preventDefault();
    void window.palaver.openExternal(url);
  }
</script>

<nav class="pv-legal" aria-label={t("legal.label")}>
  <a href={privacy} onclick={(e) => { open(e, privacy); }}>{t("about.privacy")}</a>
  <span aria-hidden="true">·</span>
  <a href={imprint} onclick={(e) => { open(e, imprint); }}>{t("legal.imprint")}</a>
</nav>
