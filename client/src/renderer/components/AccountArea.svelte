<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import {
    changePassword,
    deleteAccount,
    passwordFits,
    passwordLength,
    prepareBackupKeys,
    replaceBackupKeys,
    unlock,
  } from "../lib/account";
  import { type Api, ApiError, type KeysPayload } from "../lib/api";
  import type { BackupKey } from "../lib/e2ee";
  import { checkRequired } from "../lib/forms";
  import { t } from "../lib/i18n.svelte";
  import { keyringOf } from "../lib/keyring.svelte";
  import { ClientError, errorText } from "../lib/messages";
  import BackupKeys from "./BackupKeys.svelte";
  import LinkDeviceDialog from "./LinkDeviceDialog.svelte";
  import PhoneCodeDialog from "./PhoneCodeDialog.svelte";
  import Modal from "./Modal.svelte";
  import Field from "./ui/Field.svelte";
  import ListRow from "./ui/ListRow.svelte";
  import Notice from "./ui/Notice.svelte";
  import PasswordInput from "./ui/PasswordInput.svelte";
  import SettingsSection from "./ui/SettingsSection.svelte";

  // Settings › Dein Konto › Konto und Sicherheit: what concerns only you. Each row opens its own flow in a dialog.

  interface Props {
    api: Api;
    username: string;
    /** Account deleted: sign out on this device. */
    onDeleted: () => Promise<void>;
  }

  let { api, username, onDeleted }: Props = $props();

  type Flow =
    | { kind: "password" }
    | { kind: "backupAsk" }
    | { kind: "backupShow"; password: string; keys: BackupKey[]; recovery: KeysPayload["recovery"] }
    | { kind: "delete" }
    | { kind: "link" }
    | { kind: "phone" };

  let flow = $state<Flow | null>(null);
  let current = $state("");
  let next = $state("");
  let repeat = $state("");
  let deleteMessages = $state(false);
  let busy = $state(false);
  let error = $state("");
  /** What the last flow achieved, under the rows. */
  let done = $state("");

  const host = $derived(api.server.replace(/^https?:\/\//, ""));

  function open(kind: "password" | "backupAsk" | "delete" | "link" | "phone"): void {
    flow = { kind };
    current = "";
    next = "";
    repeat = "";
    deleteMessages = false;
    error = "";
    done = "";
  }

  function close(): void {
    if (!busy) flow = null;
  }

  async function busyWhile(action: () => Promise<void>): Promise<void> {
    busy = true;
    error = "";
    try {
      await action();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  /** The form's required fields are filled; else says so. */
  function filled(e: SubmitEvent): boolean {
    e.preventDefault();
    if (checkRequired(e.currentTarget as HTMLFormElement)) return true;
    error = t("form.required");
    return false;
  }

  function savePassword(e: SubmitEvent): void {
    if (!filled(e)) return;
    const identity = keyringOf(api).identity;
    if (!identity) {
      error = t("error.keys_missing");
      return;
    }
    if (!passwordFits(next)) {
      error = errorText(new ApiError("invalid_password", 0));
      return;
    }
    if (next !== repeat) {
      error = t("security.mismatch");
      return;
    }
    void busyWhile(async () => {
      await changePassword(api, username, identity, current, next);
      flow = null;
      done = t("security.passwordDone");
    });
  }

  function makeBackupKeys(e: SubmitEvent): void {
    if (!filled(e)) return;
    const password = current;
    void busyWhile(async () => {
      // The identity unlocked with the password proves it.
      const identity = await unlock(api, username, password);
      const { backupKeys, recovery } = await prepareBackupKeys(identity);
      flow = { kind: "backupShow", password, keys: backupKeys, recovery };
    });
  }

  function finishBackupKeys(): void {
    if (flow?.kind !== "backupShow") return;
    const { password, recovery } = flow;
    void busyWhile(async () => {
      await replaceBackupKeys(api, username, password, recovery);
      flow = null;
      done = t("security.backupDone");
    });
  }

  function removeAccount(e: SubmitEvent): void {
    if (!filled(e)) return;
    const password = current;
    void busyWhile(async () => {
      try {
        await deleteAccount(api, username, password, deleteMessages);
      } catch (err) {
        // The last admin cannot leave.
        if (err instanceof ApiError && err.code === "last_admin") throw new ClientError("security.deleteLastAdmin");
        throw err;
      }
      await onDeleted();
    });
  }
</script>

<SettingsSection title={t("security.secLogin")}>
  <dl class="pv-facts">
    <dt>{t("security.username")}</dt>
    <dd>@{username}</dd>
    <dt>{t("security.server")}</dt>
    <dd>{host}</dd>
  </dl>
  <ListRow icon="lock" label={t("security.changePassword")} onclick={() => { open("password"); }} />
</SettingsSection>

<SettingsSection title={t("security.secDevices")}>
  {#if window.palaver.scanQrCode}
    <ListRow icon="monitor" label={t("security.linkDevice")} onclick={() => { open("link"); }} />
  {:else}
    <ListRow icon="camera" label={t("phone.title")} onclick={() => { open("phone"); }} />
  {/if}
</SettingsSection>

<SettingsSection title={t("security.secRecovery")}>
  <ListRow icon="shield" label={t("security.newBackupKeys")} onclick={() => { open("backupAsk"); }} />
</SettingsSection>

<SettingsSection title={t("security.secAccount")} description={t("security.deleteSummary", { server: host })}>
  <ListRow icon="trash" danger label={t("security.deleteAccount")} onclick={() => { open("delete"); }} />
</SettingsSection>

{#if done}<p class="done" role="status">{done}</p>{/if}

{#if flow?.kind === "link"}
  <LinkDeviceDialog {api} onClose={() => (flow = null)} />
{:else if flow?.kind === "phone"}
  <PhoneCodeDialog {api} onClose={() => (flow = null)} />
{:else if flow?.kind === "password"}
  <Modal title={t("security.changePassword")} onClose={close}>
    <form id="account-password" class="pv-form" novalidate onsubmit={savePassword}>
      <Field id="account-current" label={t("security.current")}>
        <PasswordInput id="account-current" bind:value={current} required autocomplete="current-password" />
      </Field>
      <Field id="account-new" label={t("security.new")} hint={t("login.passwordHint", passwordLength)}>
        <PasswordInput
          id="account-new"
          bind:value={next}
          required
          autocomplete="new-password"
          describedby="account-new-hint"
        />
      </Field>
      <Field id="account-repeat" label={t("security.repeat")}>
        <PasswordInput id="account-repeat" bind:value={repeat} required autocomplete="new-password" />
      </Field>
      {#if error}<Notice tone="warning">{error}</Notice>{/if}
    </form>
    {#snippet actions()}
      <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={close}>{t("common.cancel")}</button>
      <button type="submit" form="account-password" class="pv-btn pv-btn--primary" disabled={busy}>
        {t("security.changePassword")}
      </button>
    {/snippet}
  </Modal>
{:else if flow?.kind === "backupAsk"}
  <Modal title={t("security.newBackupKeys")} onClose={close}>
    <form id="account-backup" class="pv-form" novalidate onsubmit={makeBackupKeys}>
      <p class="lead">{t("security.backupLead")}</p>
      <Field id="account-backup-password" label={t("security.current")}>
        <PasswordInput id="account-backup-password" bind:value={current} required autocomplete="current-password" />
      </Field>
      {#if error}<Notice tone="warning">{error}</Notice>{/if}
    </form>
    {#snippet actions()}
      <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={close}>{t("common.cancel")}</button>
      <button type="submit" form="account-backup" class="pv-btn pv-btn--primary" disabled={busy}>
        {t("security.continue")}
      </button>
    {/snippet}
  </Modal>
{:else if flow?.kind === "backupShow"}
  <Modal title={t("security.newBackupKeys")} wide onClose={close}>
    <BackupKeys
      keys={flow.keys}
      {username}
      server={api.server}
      finishLabel={t("security.finishBackup")}
      {busy}
      {error}
      onFinish={finishBackupKeys}
      onBack={close}
    />
    {#snippet actions()}{/snippet}
  </Modal>
{:else if flow?.kind === "delete"}
  <Modal title={t("security.deleteAccount")} onClose={close}>
    <form id="account-delete" class="pv-form" novalidate onsubmit={removeAccount}>
      <p class="lead">{t("security.deleteLead")}</p>
      <label class="check">
        <input type="checkbox" bind:checked={deleteMessages} />
        {t("security.deleteMessages")}
      </label>
      <p class="lead">{deleteMessages ? t("security.deleteMessagesOn") : t("security.deleteMessagesOff")}</p>
      <Field id="account-delete-password" label={t("security.current")}>
        <PasswordInput id="account-delete-password" bind:value={current} required autocomplete="current-password" />
      </Field>
      {#if error}<Notice tone="warning">{error}</Notice>{/if}
    </form>
    {#snippet actions()}
      <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={close}>{t("common.cancel")}</button>
      <button type="submit" form="account-delete" class="pv-btn pv-btn--danger" disabled={busy}>
        {t("security.deleteConfirm")}
      </button>
    {/snippet}
  </Modal>
{/if}

<style>
  .lead,
  .done {
    margin: 0;
    font: 400 var(--pv-ts-label) var(--pv-sans);
    color: var(--fg-muted);
  }

  .check {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font: 500 var(--pv-ts-label) var(--pv-sans);
  }

  .check input {
    width: 18px;
    height: 18px;
    padding: 0;
    accent-color: var(--brass);
  }
</style>
