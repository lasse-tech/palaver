<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api, LogEntry, LogLevel } from "../lib/api";
  import { dateTime } from "../lib/format";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import Badge from "./ui/Badge.svelte";

  // palaverd's in-memory log for admins (GET /api/server/log).

  interface Props {
    api: Api;
  }

  let { api }: Props = $props();

  const levels: LogLevel[] = ["info", "warn", "error"];
  const levelLabel = { info: "log.all", warn: "log.warnings", error: "log.errors" } as const;

  let level = $state<LogLevel>("info");
  let entries = $state<LogEntry[] | null>(null);
  let busy = $state(false);
  let error = $state("");

  async function load(least: LogLevel): Promise<void> {
    busy = true;
    error = "";
    try {
      const log = await api.serverLog(least);
      entries = log.entries;
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }

  // Reloads on level change.
  $effect(() => {
    void load(level);
  });

  function tone(l: string): "neutral" | "brass" | "live" {
    if (l === "ERROR") return "live";
    if (l === "WARN") return "brass";
    return "neutral";
  }

  // Resolves account and channel IDs to names; unknown ones stay IDs.
  const userKeys = new Set(["user", "reported_by", "sealed_by"]);
  const channelKeys = new Set(["channel"]);
  let userNames = $state(new Map<string, string>());
  let channelNames = $state(new Map<string, string>());

  $effect(() => {
    Promise.all([api.members(), api.channels()])
      .then(([members, channels]) => {
        userNames = new Map(members.map((m) => [String(m.id), m.display_name]));
        channelNames = new Map(
          channels.map((c) => [String(c.id), c.direct ? `@${c.peer?.display_name ?? "?"}` : `#${c.name}`]),
        );
      })
      .catch((err: unknown) => {
        console.warn("log names", err);
      });
  });

  function attrValue(key: string, value: string): string {
    const name = userKeys.has(key) ? userNames.get(value) : channelKeys.has(key) ? channelNames.get(value) : undefined;
    return name === undefined ? value : `${value} (${name})`;
  }

  const attrText = (attrs: Record<string, string>): string =>
    Object.entries(attrs)
      .map(([k, v]) => `${k}=${attrValue(k, v)}`)
      .join("  ");
</script>

<section>
  <div class="bar">
    <div class="pv-seg" role="radiogroup" aria-label={t("log.level")}>
      {#each levels as l (l)}
        <button
          type="button"
          role="radio"
          aria-checked={level === l}
          class={["pv-seg__opt", level === l && "pv-seg__opt--on"]}
          onclick={() => (level = l)}
        >
          {t(levelLabel[l])}
        </button>
      {/each}
    </div>
    <button type="button" class="pv-btn pv-btn--secondary" disabled={busy} onclick={() => void load(level)}>
      {t("log.refresh")}
    </button>
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if entries?.length === 0}
    <p class="hint">{t("log.empty")}</p>
  {:else if entries}
    <ol class="entries">
      {#each entries as e (e.seq)}
        <li>
          <div class="line">
            <Badge tone={tone(e.level)}>{e.level}</Badge>
            <time datetime={e.time}>{dateTime(e.time)}</time>
          </div>
          <p class="message">{e.message}</p>
          {#if Object.keys(e.attrs).length > 0}<p class="attrs">{attrText(e.attrs)}</p>{/if}
        </li>
      {/each}
    </ol>
  {/if}
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  .bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    flex-wrap: wrap;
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
  }

  time {
    font: 400 12px/18px var(--pv-mono);
    color: var(--fg-muted);
  }

  .message {
    margin: 0;
    font: 500 var(--pv-ts-label) var(--pv-sans);
    user-select: text;
  }

  /* Monospace, selectable, wrapping. */
  .attrs {
    margin: 0;
    font: 400 12px/18px var(--pv-mono);
    color: var(--fg-muted);
    overflow-wrap: anywhere;
    user-select: text;
  }
</style>
