<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { type Api, type Permission, type Role, type User, permissions } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { checkRequired } from "../lib/forms";
  import { errorText } from "../lib/messages";
  import { t } from "../lib/i18n.svelte";
  import Modal from "./Modal.svelte";
  import Avatar from "./ui/Avatar.svelte";
  import Badge from "./ui/Badge.svelte";

  interface Props {
    api: Api;
    /** Called after permission-relevant changes. */
    onChanged: () => Promise<void>;
    onClose: () => void;
  }

  let { api, onChanged, onClose }: Props = $props();

  let roles = $state<Role[]>([]);
  let banned = $state<User[]>([]);
  let roleId = $state<number | null>(null);
  // The editor's copy of the selected role.
  let name = $state("");
  let perms = $state<Permission[]>([]);
  let asTitle = $state(false);
  let confirmDelete = $state(false);
  let busy = $state(false);
  let error = $state("");
  let saved = $state(false);

  const role = $derived(roles.find((r) => r.id === roleId));

  async function load(select?: number): Promise<void> {
    const [r, b] = await Promise.all([api.roles(), api.bannedUsers()]);
    roles = r;
    banned = b;
    const next = r.find((x) => x.id === (select ?? roleId)) ?? r[0];
    if (next) edit(next);
  }

  function edit(r: Role): void {
    roleId = r.id;
    name = r.name;
    perms = [...r.permissions];
    asTitle = r.title ?? false;
    confirmDelete = false;
    saved = false;
  }

  let loaded = $state(false);

  $effect(() => {
    load()
      .catch((err: unknown) => {
        error = errorText(err);
      })
      .finally(() => (loaded = true));
  });

  async function run(action: () => Promise<void>): Promise<void> {
    busy = true;
    error = "";
    saved = false;
    try {
      await action();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  function toggle(p: Permission, on: boolean): void {
    perms = on ? [...perms, p] : perms.filter((x) => x !== p);
  }

  const save = (): Promise<void> =>
    run(async () => {
      if (!role) return;
      await api.updateRole(role.id, { name, permissions: perms, title: asTitle });
      await load(role.id);
      await onChanged();
      saved = true;
    });

  const create = (): Promise<void> =>
    run(async () => {
      // Unique name for the new role.
      let n = t("roles.new");
      for (let i = 2; roles.some((r) => r.name === n); i++) n = `${t("roles.new")} ${String(i)}`;
      const r = await api.createRole(n, ["view_channel", "send_messages", "attach_files", "connect", "speak"], 1);
      await load(r.id);
    });

  const remove = (): Promise<void> =>
    run(async () => {
      if (!role) return;
      await api.deleteRole(role.id);
      roleId = null;
      await load();
      await onChanged();
    });

  const unban = (u: User): Promise<void> =>
    run(async () => {
      await api.unbanUser(u.id);
      await load();
      await onChanged();
    });
</script>

<Modal title={t("roles.title")} wide ready={loaded} {onClose}>
  <div class="roles">
    <ul class="list" aria-label={t("roles.title")}>
      {#each roles as r (r.id)}
        <li>
          <button
            type="button"
            class={["pv-channel", r.id === roleId && "pv-channel--active"]}
            aria-current={r.id === roleId ? "true" : undefined}
            onclick={() => {
              edit(r);
            }}
          >
            <span class="pv-channel__name">{r.name}</span>
            {#if r.is_default}<Badge>{t("roles.default")}</Badge>{/if}
          </button>
        </li>
      {/each}
      <li>
        <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" disabled={busy} onclick={create}>
          {t("roles.new")}
        </button>
      </li>
    </ul>

    {#if role}
      <form
        class="editor"
        novalidate
        onsubmit={(e) => {
          e.preventDefault();
          if (!checkRequired(e.currentTarget)) {
            error = t("form.required");
            return;
          }
          void save();
        }}
      >
        <label class="field">
          {t("roles.name")}
          <input bind:value={name} maxlength="32" required />
          <span class="hint">{t("roles.nameHint")}</span>
        </label>
        <label class="check">
          <input type="checkbox" bind:checked={asTitle} />
          <span>{t("roles.asTitle")}</span>
        </label>
        <p class="hint">
          {t("roles.members", { n: role.members })}
        </p>
        <fieldset>
          <legend class="overline">{t("roles.permissions")}</legend>
          {#each permissions as p (p)}
            <label class="check">
              <input
                type="checkbox"
                checked={perms.includes(p)}
                onchange={(e) => {
                  toggle(p, e.currentTarget.checked);
                }}
              />
              <span>{t(`perm.${p}`)}</span>
            </label>
          {/each}
        </fieldset>
        <div class="row">
          {#if !role.is_default}
            {#if confirmDelete}
              <span class="question">{t("roles.deleteConfirm", { name: role.name })}</span>
              <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={() => (confirmDelete = false)}>
                {t("common.cancel")}
              </button>
              <button type="button" class="pv-btn pv-btn--danger pv-btn--sm" disabled={busy} onclick={remove}>
                {t("roles.deleteYes")}
              </button>
            {:else}
              <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={() => (confirmDelete = true)}>
                {t("roles.delete")}
              </button>
            {/if}
          {/if}
          <span class="spacer"></span>
          {#if saved}<span class="hint" role="status">{t("roles.saved")}</span>{/if}
          <button type="submit" class="pv-btn pv-btn--primary pv-btn--sm" disabled={busy}>{t("common.save")}</button>
        </div>
      </form>
    {/if}
  </div>

  <h3 class="overline">{t("roles.banned")}</h3>
  {#if banned.length === 0}
    <p class="hint">{t("roles.bannedNone")}</p>
  {:else}
    <ul class="banned">
      {#each banned as u (u.id)}
        <li>
          <Avatar name={u.display_name} src={avatars.url(api, u.id, u.avatar_version)} size="sm" />
          <span class="who">{u.display_name} <span class="hint">@{u.username}</span></span>
          <button type="button" class="pv-btn pv-btn--secondary pv-btn--sm" disabled={busy} onclick={() => unban(u)}>
            {t("roles.unban")}
          </button>
        </li>
      {/each}
    </ul>
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--secondary" onclick={onClose}>{t("common.close")}</button>
  {/snippet}
</Modal>

<style>
  .roles {
    display: grid;
    grid-template-columns: minmax(140px, 200px) minmax(0, 1fr);
    gap: var(--space-4);
  }

  @media (width < 700px) {
    .roles {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  .list,
  .banned {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .editor {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    min-width: 0;
  }

  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }

  legend {
    margin-bottom: var(--space-1);
  }

  .check {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font: 400 var(--pv-ts-label) var(--pv-sans);
  }

  .check input {
    width: 16px;
    height: 16px;
    accent-color: var(--brass);
  }

  .row {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex-wrap: wrap;
  }

  .spacer {
    flex: 1;
  }

  .question {
    font: 500 var(--pv-ts-caption) var(--pv-sans);
    color: var(--live);
  }

  h3 {
    margin: var(--space-2) 0 0;
  }

  .banned li {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }

  .who {
    flex: 1;
    min-width: 0;
  }
</style>
