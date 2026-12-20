<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";

  import type { Api, AuditEntry, Member } from "../lib/api";
  import { dateTime } from "../lib/format";
  import { i18n, isKey, t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import Badge from "./ui/Badge.svelte";

  // Audit log (docs/audit.md), newest first, paged on scroll.

  interface Props {
    api: Api;
  }

  let { api }: Props = $props();

  const pageSize = 50;

  let entries = $state<AuditEntry[]>([]);
  let actions = $state<string[]>([]);
  let members = $state<Member[]>([]);
  /** Filters; "": all; actor: account ID. */
  let action = $state("");
  let actor = $state("");
  let loading = $state(false);
  let done = $state(false);
  let error = $state("");
  let sentinel = $state<HTMLElement>();
  /** End of the list in view. */
  let atEnd = false;
  /** Filter generation; stale answers are dropped. */
  let generation = 0;

  interface Filter {
    action: string;
    actor: string;
  }

  async function more(filter: Filter): Promise<void> {
    if (loading || done) return;
    loading = true;
    error = "";
    const gen = generation;
    try {
      const page = await api.auditLog({
        before: entries.at(-1)?.id,
        limit: pageSize,
        action: filter.action || undefined,
        actor: filter.actor ? Number(filter.actor) : undefined,
      });
      if (gen !== generation) return;
      entries.push(...page.entries);
      actions = page.actions;
      done = page.entries.length < pageSize;
    } catch (err) {
      if (gen === generation) error = errorText(err);
    } finally {
      if (gen === generation) loading = false;
    }
    // End still in view: load more.
    if (gen === generation && atEnd && !done && !error) void more(filter);
  }

  function restart(filter: Filter): void {
    generation++;
    entries = [];
    done = false;
    loading = false;
    error = "";
    void more(filter);
  }

  // Reload on filter change.
  $effect(() => {
    const filter = { action, actor };
    untrack(() => {
      restart(filter);
    });
  });

  $effect(() => {
    const el = sentinel;
    if (!el) return;
    const observer = new IntersectionObserver(
      (items) => {
        atEnd = items.some((i) => i.isIntersecting);
        if (atEnd) void more({ action, actor });
      },
      { rootMargin: "200px" },
    );
    observer.observe(el);
    return () => {
      observer.disconnect();
    };
  });

  $effect(() => {
    api
      .members()
      .then((list) => {
        members = list.toSorted((a, b) => a.display_name.localeCompare(b.display_name, i18n.locale));
      })
      .catch((err: unknown) => {
        console.warn("audit members", err);
      });
  });

  const memberNames = $derived(new Map(members.map((m) => [m.id, m.display_name])));

  function actionLabel(a: string): string {
    const key = `audit.action.${a}`;
    return isKey(key) ? t(key) : a;
  }

  function channelText(e: AuditEntry): string {
    if (e.channel_name !== null) return `#${e.channel_name}`;
    return e.channel_id === null ? "" : `#${String(e.channel_id)}`;
  }

  function targetText(e: AuditEntry): string {
    if (e.target_type === "sound" && e.target_name !== null) {
      const key = `sound.${e.target_name}`;
      if (isKey(key)) return t(key);
    }
    if (e.target_name !== null) return e.target_name;
    return e.target_id === null ? t("audit.unknownAccount") : `#${String(e.target_id)}`;
  }

  /** Entry as a sentence. */
  function sentence(e: AuditEntry): string {
    const who = e.actor_name ?? (e.details?.source === "cli" ? t("audit.cli") : t("audit.someone"));
    const author = e.details?.author;
    const params = {
      actor: who,
      target: targetText(e),
      channel: channelText(e),
      author: typeof author === "string" && author !== "" ? author : t("audit.someone"),
    };
    const key = e.action === "message_deleted" && e.details?.own !== true ? "audit.a.message_deleted_mod" : `audit.a.${e.action}`;
    return isKey(key) ? t(key, params) : `${who}: ${e.action}`;
  }

  // Details already in the sentence.
  const told = new Set(["own", "author", "author_id", "source"]);
  // Details with translated codes (audit.v.*).
  const coded = new Set(["via", "reason", "operation", "kind"]);

  function bytes(n: number): string {
    const mb = n >= 1024 * 1024;
    return new Intl.NumberFormat(i18n.locale, {
      style: "unit",
      unit: mb ? "megabyte" : "kilobyte",
      maximumFractionDigits: 1,
    }).format(n / (mb ? 1024 * 1024 : 1024));
  }

  function flag(f: unknown): string {
    const key = `perm.${String(f)}`;
    return isKey(key) ? t(key) : String(f);
  }

  function isRecord(v: unknown): v is Record<string, unknown> {
    return typeof v === "object" && v !== null && !Array.isArray(v);
  }

  function list(v: unknown, each: (x: unknown) => string): string {
    return Array.isArray(v) && v.length > 0 ? v.map(each).join(", ") : "–";
  }

  function value(key: string, v: unknown): string {
    if (isRecord(v) && "from" in v && "to" in v) return `${value(key, v.from)} → ${value(key, v.to)}`;
    if (key === "permissions") return list(v, flag);
    if (key === "overrides") {
      return list(v, (o) => {
        if (!isRecord(o)) return String(o);
        const allow = Array.isArray(o.allow) ? o.allow.map((f) => `+${flag(f)}`) : [];
        const deny = Array.isArray(o.deny) ? o.deny.map((f) => `−${flag(f)}`) : [];
        return `${String(o.role)}: ${[...allow, ...deny].join(" ") || t("audit.inherit")}`;
      });
    }
    if (Array.isArray(v)) return list(v, (x) => value(key, x));
    if (v === null || v === undefined) return "–";
    if (typeof v === "boolean") return t(v ? "audit.yes" : "audit.no");
    if (typeof v === "number") {
      if (key === "size") return bytes(v);
      if (key === "sealed_by") return memberNames.get(v) ?? `#${String(v)}`;
      return new Intl.NumberFormat(i18n.locale).format(v);
    }
    if (typeof v === "string") {
      const k = `audit.v.${v}`;
      return coded.has(key) && isKey(k) ? t(k) : v;
    }
    return JSON.stringify(v);
  }

  function detailsText(e: AuditEntry): string {
    if (!e.details) return "";
    return Object.entries(e.details)
      .filter(([k]) => !told.has(k))
      .map(([k, v]) => {
        const label = `audit.d.${k}`;
        return `${isKey(label) ? t(label) : k}: ${value(k, v)}`;
      })
      .join(" · ");
  }

  function tone(a: string): "neutral" | "brass" | "live" {
    if (a.endsWith("_failed") || a === "user_banned" || a === "user_deleted" || a === "voice_kicked") return "live";
    if (a.startsWith("user_") || a.startsWith("role_") || a.includes("deleted") || a === "voice_muted") return "brass";
    return "neutral";
  }
</script>

<section>
  <div class="bar">
    <label class="field filter">
      {t("audit.filterAction")}
      <select bind:value={action}>
        <option value="">{t("audit.all")}</option>
        {#each actions as a (a)}
          <option value={a}>{actionLabel(a)}</option>
        {/each}
      </select>
    </label>
    <label class="field filter">
      {t("audit.filterActor")}
      <select bind:value={actor}>
        <option value="">{t("audit.everyone")}</option>
        {#each members as m (m.id)}
          <option value={String(m.id)}>{m.display_name}</option>
        {/each}
      </select>
    </label>
    <button type="button" class="pv-btn pv-btn--secondary" disabled={loading} onclick={() => {
        restart({ action, actor });
      }}>
      {t("log.refresh")}
    </button>
  </div>
  {#if done && entries.length === 0 && !error}
    <p class="hint">{t("log.empty")}</p>
  {/if}
  <ol class="entries">
    {#each entries as e (e.id)}
      <li>
        <div class="line">
          <Badge tone={tone(e.action)}>{actionLabel(e.action)}</Badge>
          <time datetime={e.at}>{dateTime(e.at)}</time>
          {#if e.ip}<span class="ip" title={t("audit.ip")}>{e.ip}</span>{/if}
        </div>
        <p class="message">{sentence(e)}</p>
        {#if detailsText(e)}<p class="attrs">{detailsText(e)}</p>{/if}
      </li>
    {/each}
  </ol>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if loading}<p class="hint">{t("server.loading")}</p>{/if}
  {#if !done}<div bind:this={sentinel} class="sentinel" aria-hidden="true"></div>{/if}
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  .bar {
    display: flex;
    align-items: flex-end;
    gap: var(--space-2);
    flex-wrap: wrap;
  }

  .filter {
    flex: 1 1 10rem;
    min-width: 0;
  }

  .hint {
    margin: 0;
  }

  .entries {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
  }

  li {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: var(--space-2) 0;
    border-bottom: 1px solid var(--line);
  }

  .line {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex-wrap: wrap;
  }

  time,
  .ip {
    font: 400 12px/18px var(--pv-mono);
    color: var(--fg-muted);
  }

  .ip {
    margin-left: auto;
    user-select: text;
  }

  .message {
    margin: 0;
    font: 500 var(--pv-ts-label) var(--pv-sans);
    user-select: text;
  }

  /* Technical values. */
  .attrs {
    margin: 0;
    font: 400 12px/18px var(--pv-mono);
    color: var(--fg-muted);
    overflow-wrap: anywhere;
    user-select: text;
  }

  .sentinel {
    height: 1px;
  }
</style>
