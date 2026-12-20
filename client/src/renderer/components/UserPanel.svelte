<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api, Presence, User } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { t } from "../lib/i18n.svelte";
  import Avatar from "./ui/Avatar.svelte";
  import IconButton from "./ui/IconButton.svelte";

  // The sidebar's foot: own profile, settings, sign out.

  interface Props {
    api: Api;
    user: User;
    /** The status last reported. */
    status: Presence;
    /** The own profile is open. */
    profileOpen: boolean;
    onProfile: (anchor: HTMLElement) => void;
    onSettings: () => void;
    onSignOut: () => void;
  }

  let { api, user, status, profileOpen, onProfile, onSettings, onSignOut }: Props = $props();
</script>

<footer>
  <button
    type="button"
    class={["me", profileOpen && "me--open"]}
    aria-haspopup="dialog"
    aria-expanded={profileOpen}
    onclick={(e) => {
      onProfile(e.currentTarget);
    }}
  >
    <Avatar name={user.display_name} src={avatars.url(api, user.id, user.avatar_version)} size="md" presence={status} />
    <span class="names">
      <span class="display">{user.display_name}</span>
      <!-- The own status, never the login name. -->
      <span class="username">{t(`status.${status}`)}</span>
    </span>
  </button>
  <IconButton icon="sliders" size="sm" label={t("common.settings")} onclick={onSettings} />
  <IconButton icon="log-out" size="sm" label={t("main.signOut")} onclick={onSignOut} />
</footer>

<style>
  /* On the app frame colour (bg-0). */
  footer {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-3);
    background: var(--bg-0);
  }

  .me {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-1);
    border: 0;
    border-radius: var(--pv-radius-md);
    background: transparent;
    color: var(--fg);
    text-align: left;
    cursor: pointer;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .me:hover {
      background: var(--bg-400);
    }
  }

  .me:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  .me.me--open {
    background: var(--bg-400);
  }

  .names {
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .display {
    font: 600 var(--pv-ts-label) var(--pv-sans);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .username {
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
