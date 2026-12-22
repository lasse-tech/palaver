<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  // Channel settings: name and per-role overrides.
  import { untrack } from "svelte";

  import { type Api, type Channel, type ChannelOverride, type Permission, type Role, permissionsFor } from "../lib/api";
  import { checkRequired, stillMissing } from "../lib/forms";
  import { errorText } from "../lib/messages";
  import { t } from "../lib/i18n.svelte";
  import MinutesTemplates from "./MinutesTemplates.svelte";
  import type { EventStream } from "../lib/events.svelte";
  import Modal from "./Modal.svelte";
  import VisibleFor from "./VisibleFor.svelte";

  interface Props {
    api: Api;
    channel: Channel;
    /** The own account ID, for templates (docs/e2ee.md). */
    userId: number;
    events: EventStream;
    onDone: () => Promise<void>;
    onClose: () => void;
  }

  let { api, channel, userId, events, onDone, onClose }: Props = $props();

  type Choice = "deny" | "inherit" | "allow";
  const choices: Choice[] = ["deny", "inherit", "allow"];

  let roles = $state<Role[]>([]);
  /** Override choice per role ID and permission. */
  let grants = $state<Record<number, Partial<Record<Permission, Choice>>>>({});
  let roleId = $state<number | null>(null);
  let loaded = $state(false);
  let busy = $state(false);
  let error = $state("");
  let name = $state(untrack(() => channel.name));
  /** Voice user limit; empty or 0: none. */
  let limit = $state<number | null>(untrack(() => (channel.user_limit === undefined || channel.user_limit === 0 ? null : channel.user_limit)));
  /** Required fields left empty (#13). */
  let missing = $state(false);

  const role = $derived(roles.find((r) => r.id === roleId));
  /** Override flags for this channel's kind. */
  const flags = $derived(permissionsFor(channel.kind));
  /** Permissions the user holds here; only these are editable. */
  const own = $derived(new Set(channel.permissions ?? []));

  $effect(() => {
    void Promise.all([api.roles(), api.channelOverrides(channel.id)])
      .then(([r, overrides]) => {
        roles = r;
        grants = fromOverrides(overrides);
        roleId = r.find((x) => x.is_default)?.id ?? r[0]?.id ?? null;
      })
      .catch((err: unknown) => {
        error = errorText(err);
      })
      .finally(() => (loaded = true));
  });

  function fromOverrides(overrides: ChannelOverride[]): Record<number, Partial<Record<Permission, Choice>>> {
    const out: Record<number, Partial<Record<Permission, Choice>>> = {};
    for (const o of overrides) {
      const g: Partial<Record<Permission, Choice>> = {};
      for (const p of o.allow) g[p] = "allow";
      for (const p of o.deny) g[p] = "deny";
      out[o.role_id] = g;
    }
    return out;
  }

  function choice(id: number, p: Permission): Choice {
    return grants[id]?.[p] ?? "inherit";
  }

  function pick(id: number, p: Permission, c: Choice): void {
    grants[id] = { ...grants[id], [p]: c };
  }

  /** Arrow-key navigation within a row of choices. */
  function onSegKey(e: KeyboardEvent, id: number, p: Permission): void {
    const i = choices.indexOf(choice(id, p));
    let next: number | null = null;
    if (e.key === "ArrowRight" || e.key === "ArrowDown") next = (i + 1) % choices.length;
    if (e.key === "ArrowLeft" || e.key === "ArrowUp") next = (i + choices.length - 1) % choices.length;
    const c = next === null ? undefined : choices[next];
    if (c === undefined) return;
    e.preventDefault();
    pick(id, p, c);
    const target = e.currentTarget;
    if (target instanceof HTMLElement) target.querySelectorAll("button")[next ?? 0]?.focus();
  }

  /** Default role: "everyone" of the visibility choice. */
  const everyone = $derived(roles.find((r) => r.is_default));
  const restricted = $derived(everyone !== undefined && choice(everyone.id, "view_channel") === "deny");
  const allowed = $derived(
    roles.filter((r) => !r.is_default && choice(r.id, "view_channel") === "allow").map((r) => r.id),
  );

  /** Visibility as view_channel overrides: denied to the default role, allowed to the chosen roles. */
  function setVisible(restrict: boolean, ids: number[]): void {
    if (!everyone) return;
    pick(everyone.id, "view_channel", restrict ? "deny" : "inherit");
    for (const r of roles) {
      if (r.is_default) continue;
      const want = restrict && ids.includes(r.id);
      if (want) pick(r.id, "view_channel", "allow");
      else if (choice(r.id, "view_channel") === "allow") pick(r.id, "view_channel", "inherit");
    }
  }

  const adjusted = (id: number): boolean => flags.some((p) => choice(id, p) !== "inherit");

  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    missing = !checkRequired(e.currentTarget as HTMLFormElement);
    if (missing) return;
    busy = true;
    error = "";
    try {
      if (name.trim() !== channel.name) await api.renameChannel(channel.id, name);
      const wanted = channel.kind === "voice" ? Math.trunc(limit ?? 0) : 0;
      if (channel.kind === "voice" && wanted !== (channel.user_limit ?? 0)) await api.setUserLimit(channel.id, wanted);
      const overrides: ChannelOverride[] = roles.map((r) => ({
        role_id: r.id,
        // Drops flags not valid for this kind.
        allow: flags.filter((p) => choice(r.id, p) === "allow"),
        deny: flags.filter((p) => choice(r.id, p) === "deny"),
      }));
      await api.setChannelOverrides(
        channel.id,
        overrides.filter((o) => o.allow.length > 0 || o.deny.length > 0),
      );
      await onDone();
      onClose();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  const label: Record<Choice, "perms.deny" | "perms.inherit" | "perms.allow"> = {
    deny: "perms.deny",
    inherit: "perms.inherit",
    allow: "perms.allow",
  };
</script>

<form novalidate onsubmit={save} oninput={(e) => (missing = missing && stillMissing(e.currentTarget))}>
  <Modal title={t("channel.editTitle", { name: channel.name })} wide ready={loaded} {onClose}>
    <label class="field">
      {t("channel.name")}
      <input bind:value={name} maxlength="64" required />
      <span class="hint">{t("channel.nameHint")}</span>
    </label>
    {#if channel.kind === "voice"}
      <label class="field">
        {t("channel.userLimit")}
        <input type="number" bind:value={limit} min="0" max="99" step="1" inputmode="numeric" />
        <span class="hint">{t("channel.userLimitHint")}</span>
      </label>
    {/if}
    {#if everyone && !channel.landing}
      <VisibleFor {roles} {restricted} {allowed} disabled={!own.has("view_channel")} onChange={setVisible} />
    {/if}
    <h3 class="overline">{t("channel.permissions")}</h3>
    {#if roles.length > 0 && roleId !== null}
      <label class="field">
        {t("perms.role")}
        <select bind:value={roleId}>
          {#each roles as r (r.id)}
            <option value={r.id}>{adjusted(r.id) ? t("perms.roleAdjusted", { name: r.name }) : r.name}</option>
          {/each}
        </select>
      </label>
      {#if role?.permissions.includes("admin")}
        <p class="hint">{t("perm.admin")}</p>
      {:else if role}
        <ul class="flags">
          {#each flags as p (p)}
            {@const rid = role.id}
            {@const locked = !own.has(p)}
            <li>
              <span class="flag">
                <span class="name">{t(`perm.${p}`)}</span>
                <span class="hint"
                  >{locked
                    ? t("perms.notOwn")
                    : role.permissions.includes(p)
                      ? t("perms.roleHas")
                      : t("perms.roleLacks")}</span
                >
              </span>
              <div
                class="pv-seg"
                role="radiogroup"
                tabindex="-1"
                aria-label={t(`perm.${p}`)}
                onkeydown={(e) => {
                  if (!locked) onSegKey(e, rid, p);
                }}
              >
                {#each choices as c (c)}
                  {@const on = choice(rid, p) === c}
                  <button
                    type="button"
                    role="radio"
                    aria-checked={on}
                    tabindex={on ? 0 : -1}
                    disabled={locked}
                    class={["pv-seg__opt", on && "pv-seg__opt--on", on && c]}
                    onclick={() => {
                      pick(rid, p, c);
                    }}
                  >
                    {t(label[c])}
                  </button>
                {/each}
              </div>
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
    {#if channel.kind === "voice" && !channel.landing}
      <MinutesTemplates {api} {channel} {userId} {events} />
    {/if}
    {#if missing}<p class="error" role="alert">{t("form.required")}</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#snippet actions()}
      <button type="button" class="pv-btn pv-btn--secondary" onclick={onClose}>{t("common.cancel")}</button>
      <button type="submit" class="pv-btn pv-btn--primary" disabled={busy || roles.length === 0}>{t("common.save")}</button>
    {/snippet}
  </Modal>
</form>

<style>
  .pv-seg__opt:disabled {
    cursor: not-allowed;
    color: var(--fg-muted);
  }

  .lead {
    margin: 0;
    color: var(--fg-muted);
  }

  .flags {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    flex-wrap: wrap;
  }

  .flag {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .name {
    font: 500 var(--pv-ts-label) var(--pv-sans);
  }

  /* Chosen deny/allow: live and pulse colours. */
  .pv-seg__opt--on.deny {
    color: var(--live);
  }

  .pv-seg__opt--on.allow {
    color: var(--pulse);
  }
</style>
