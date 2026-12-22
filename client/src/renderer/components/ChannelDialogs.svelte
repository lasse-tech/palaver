<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";

  import type { Api, ChannelKind, Role } from "../lib/api";
  import type { ChannelDialog } from "../lib/dialogs";
  import { checkRequired, stillMissing } from "../lib/forms";
  import { errorText } from "../lib/messages";
  import { t } from "../lib/i18n.svelte";
  import Modal from "./Modal.svelte";
  import VisibleFor from "./VisibleFor.svelte";

  interface Props {
    api: Api;
    dialog: ChannelDialog;
    position: number;
    onDone: () => Promise<void>;
    onClose: () => void;
  }

  let { api, dialog, position, onDone, onClose }: Props = $props();

  let name = $state("");
  // Initial kind from the dialog; switchable.
  let channelKind = $state<ChannelKind>(untrack(() => (dialog.kind === "create" ? dialog.channelKind : "voice")));
  // Name of the channel to delete.
  const deleteName = $derived(dialog.kind === "delete" ? dialog.channel.name : "");
  let busy = $state(false);
  let error = $state("");
  /** Required fields left empty (#13). */
  let missing = $state(false);
  let roles = $state<Role[]>([]);
  let restricted = $state(false);
  let allowed = $state<number[]>([]);
  const everyone = $derived(roles.find((r) => r.is_default));

  $effect(() => {
    if (dialog.kind !== "create") return;
    void api
      .roles()
      .then((r) => (roles = r))
      .catch(() => (roles = []));
  });

  async function submit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    missing = !checkRequired(e.currentTarget as HTMLFormElement);
    if (missing) return;
    busy = true;
    error = "";
    try {
      if (dialog.kind === "create") {
        const c = await api.createChannel(channelKind, name, position);
        if (restricted && everyone) {
          await api.setChannelOverrides(c.id, [
            { role_id: everyone.id, allow: [], deny: ["view_channel"] },
            ...allowed.map((id) => ({ role_id: id, allow: ["view_channel" as const], deny: [] })),
          ]);
        }
      } else await api.deleteChannel(dialog.channel.id);
      await onDone();
      onClose();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<form novalidate onsubmit={submit} oninput={(e) => (missing = missing && stillMissing(e.currentTarget))}>
  {#if dialog.kind === "create"}
    <Modal title={t("channel.createTitle")} {onClose}>
      <label class="field">
        {t("channel.kind")}
        <select bind:value={channelKind}>
          <option value="voice">{t("channel.kindVoice")}</option>
          <option value="text">{t("channel.kindText")}</option>
        </select>
      </label>
      <label class="field">
        {t("channel.name")}
        <input bind:value={name} maxlength="64" required />
        <span class="hint">{t("channel.nameHint")}</span>
      </label>
      {#if everyone}
        <VisibleFor
          {roles}
          {restricted}
          {allowed}
          onChange={(r: boolean, ids: number[]) => {
            restricted = r;
            allowed = ids;
          }}
        />
      {/if}
      {#if missing}<p class="error" role="alert">{t("form.required")}</p>{/if}
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      {#snippet actions()}
        <button type="button" class="pv-btn pv-btn--secondary" onclick={onClose}>{t("common.cancel")}</button>
        <button type="submit" class="pv-btn pv-btn--primary" disabled={busy}>{t("channel.create")}</button>
      {/snippet}
    </Modal>
  {:else}
    <Modal title={t("channel.deleteTitle")} {onClose}>
      <p class="body">{t("channel.deleteBody", { name: deleteName })}</p>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      {#snippet actions()}
        <button type="button" class="pv-btn pv-btn--secondary" onclick={onClose}>{t("common.cancel")}</button>
        <button type="submit" class="pv-btn pv-btn--danger" disabled={busy}>{t("channel.delete")}</button>
      {/snippet}
    </Modal>
  {/if}
</form>

<style>
  .body {
    margin: 0;
  }
</style>
