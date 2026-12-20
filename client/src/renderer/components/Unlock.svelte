<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { unlock } from "../lib/account";
  import type { Api, Me } from "../lib/api";
  import type { Identity } from "../lib/e2ee";
  import { t } from "../lib/i18n.svelte";
  import SignOutConfirm from "./SignOutConfirm.svelte";
  import { checkRequired, stillMissing } from "../lib/forms";
  import { errorText } from "../lib/messages";
  import { signInWindow } from "../lib/windowshape";
  import Field from "./ui/Field.svelte";
  import Logo from "./ui/Logo.svelte";
  import Notice from "./ui/Notice.svelte";
  import PasswordInput from "./ui/PasswordInput.svelte";
  import Screen from "./ui/Screen.svelte";

  // The account has keys, but this device has not unlocked them yet.
  interface Props {
    api: Api;
    me: Me;
    onDone: (identity: Identity) => Promise<void>;
    onLogout: () => void;
    /** Back to a server that is ready (the window keeps its size). */
    onCancel?: (() => void) | undefined;
  }

  let { api, me, onDone, onLogout, onCancel }: Props = $props();

  /** The sign-out confirmation is open. */
  let confirmSignOut = $state(false);

  // Desktop: the sign-in window.
  $effect(() => {
    if (!onCancel) signInWindow();
  });

  let password = $state("");
  let busy = $state(false);
  let error = $state("");
  /** Required fields left empty (#13). */
  let missing = $state(false);

  async function submit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    missing = !checkRequired(e.currentTarget as HTMLFormElement);
    if (missing) return;
    busy = true;
    error = "";
    try {
      await onDone(await unlock(api, me.user.username, password));
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

{#snippet head()}<Logo size={28} />{/snippet}

<Screen
  title={t("unlock.title")}
  caption={t("unlock.as", { name: me.user.display_name, server: api.server.replace(/^https?:\/\//, "") })}
  leading={head}
  onsubmit={(e: SubmitEvent) => void submit(e)}
  oninput={(e: Event & { currentTarget: HTMLFormElement }) => (missing = missing && stillMissing(e.currentTarget))}
>
  {#if missing}<Notice tone="warning">{t("form.required")}</Notice>{/if}
  {#if error}<Notice tone="warning">{error}</Notice>{/if}
  <Field id="unlock-password" label={t("login.password")}>
    <PasswordInput id="unlock-password" bind:value={password} required autocomplete="current-password" />
  </Field>
  {#snippet footer()}
    <button type="submit" class="pv-btn pv-btn--primary" disabled={busy}>{t("unlock.submit")}</button>
    {#if onCancel}<button type="button" class="pv-btn pv-btn--ghost" onclick={onCancel}>{t("common.cancel")}</button>{/if}
    <button type="button" class="pv-btn pv-btn--ghost" onclick={() => (confirmSignOut = true)}>{t("main.signOut")}</button>
  {/snippet}
</Screen>

{#if confirmSignOut}
  <SignOutConfirm onConfirm={onLogout} onClose={() => (confirmSignOut = false)} />
{/if}
