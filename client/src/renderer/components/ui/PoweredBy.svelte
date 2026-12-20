<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";
  import Logo from "./Logo.svelte";

  // "powered by Palaver" on the web client's sign-in screen; leads to the app downloads.

  const url = "https://palaver.social/";

  function open(e: MouseEvent): void {
    e.preventDefault();
    void window.palaver.openExternal(url);
  }
</script>

<a class="powered" href={url} onclick={open}>
  <Logo size={40} />
  <span class="text">
    <span class="name">{t("powered.by")} <strong>Palaver</strong></span>
    <span class="apps">{t("powered.apps")}</span>
  </span>
</a>

<style>
  .powered {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: var(--space-3);
    padding: var(--space-3);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    color: var(--fg);
    text-decoration: none;
  }
  .powered:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  @media (hover: hover), (pointer: fine), (pointer: none) {
    .powered:hover {
      border-color: var(--brass-text);
    }
  }
  .text {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .name {
    font: 500 var(--pv-ts-title) var(--pv-display);
  }
  .name strong {
    font-weight: var(--pv-fw-bold);
  }
  .apps {
    font: 400 var(--pv-ts-label) var(--pv-sans);
    color: var(--fg-muted);
  }
</style>
