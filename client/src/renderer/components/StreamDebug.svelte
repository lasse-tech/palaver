<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import { type StreamStats, StreamStatsReader } from "../lib/share";
  import type { ScreenShare } from "../lib/voice.svelte";

  // Stream debug stats of one screen, sent or received, every two seconds.

  interface Props {
    screen: ScreenShare;
  }

  let { screen: s }: Props = $props();

  let stats = $state<StreamStats | null>(null);
  /** Received screens: the size adaptiveStream asks for. */
  let requested = $state<{ width: number; height: number; dpr: number } | null>(null);
  // Reader per track, kept across effect runs.
  let reader: { track: unknown; stats: StreamStatsReader } | null = null;
  // Own share: outbound; others: inbound while played.
  const track = $derived(s.isLocal ? s.source : s.paused ? null : s.track);
  $effect(() => {
    const source = track;
    if (!source) {
      stats = null;
      return;
    }
    if (reader?.track !== source) reader = { track: source, stats: new StreamStatsReader() };
    const current = reader.stats;
    let stopped = false;
    const read = (): void => {
      source.getRTCStatsReport().then(
        (r) => {
          // No video in the report: keep the last reading.
          const next = r ? current.read(r) : null;
          if (!stopped && next) stats = next;
          if (!stopped) requested = s.isLocal ? null : requestedSize(source.attachedElements);
        },
        (err: unknown) => {
          console.warn("stream stats", err);
        },
      );
    };
    read();
    const timer = setInterval(read, 2000);
    return () => {
      stopped = true;
      clearInterval(timer);
    };
  });

  /** As adaptiveStream in voice.svelte.ts: largest attached element in device pixels, up to 2 per CSS pixel. */
  function requestedSize(elements: HTMLMediaElement[]): { width: number; height: number; dpr: number } | null {
    const dpr = window.devicePixelRatio;
    const density = Math.min(2, dpr);
    let best: { width: number; height: number; dpr: number } | null = null;
    for (const e of elements) {
      const width = Math.round(e.clientWidth * density);
      const height = Math.round(e.clientHeight * density);
      if (!best || width + height > best.width + best.height) best = { width, height, dpr };
    }
    return best;
  }

  const note = $derived(
    track
      ? t("stream.debug.waiting")
      : s.paused
        ? t("stream.debug.paused")
        : t("stream.debug.notPlayed"),
  );
</script>

<section class="screen">
  <h3>{s.isLocal ? t("stream.debug.sending") : t("stream.debug.receiving", { name: s.name })}</h3>
  {#if stats}
    <dl aria-label={t(stats.sending ? "stream.stats.sent" : "stream.stats.received")}>
      <dt>{t("stream.stats.codec")}</dt>
      <dd>{stats.codec || "–"} · {stats.implementation || "–"}</dd>
      <dt>{t("stream.stats.hardware")}</dt>
      <dd>{stats.hardware === null ? "–" : stats.hardware ? t("stream.stats.yes") : t("stream.stats.no")}</dd>
      {#if stats.limit !== null}
        <dt>{t("stream.stats.limit")}</dt>
        <dd class={[stats.limit !== "none" && stats.limit !== "receiver" && "bad"]}>{t(`stream.stats.limit.${stats.limit}`)}</dd>
      {/if}
      {#if stats.lost !== null}
        <dt>{t("stream.stats.lost")}</dt>
        <dd class={[stats.lost > 0 && "bad"]}>{stats.lost}</dd>
      {/if}
      {#if stats.route}
        <dt>{t("stream.stats.route")}</dt>
        <dd class={[stats.route.type === "relay" && "bad"]}>
          {t(stats.route.type === "relay" ? "stream.stats.route.relay" : stats.route.type === "host" ? "stream.stats.route.direct" : "stream.stats.route.nat")}
          · {stats.route.protocol.toUpperCase() || "–"}{#if stats.route.rttMs !== null}
            · {stats.route.rttMs} ms{/if}
        </dd>
        {#if stats.sending && stats.route.availableKbps !== null}
          <dt>{t("stream.stats.available")}</dt>
          <dd>{stats.route.availableKbps} kbit/s</dd>
        {/if}
      {/if}
      {#if requested}
        <dt>{t("stream.stats.requested")}</dt>
        <dd>{requested.width}×{requested.height} · dpr {Math.round(requested.dpr * 100) / 100}</dd>
      {/if}
      {#each stats.layers as l, i (i)}
        <dt>{l.rid || l.scalability || t("stream.stats.layer")}</dt>
        {#if l.paused}
          <dd class="off">{t("stream.stats.layerPaused")}</dd>
        {:else}
          <dd>
            {l.width}×{l.height} · {l.fps} fps · {l.kbps} kbit/s{#if l.codingMs !== null}
              · {l.codingMs.toFixed(1)} ms{/if}
          </dd>
        {/if}
      {/each}
    </dl>
  {:else}
    <p class="note">{note}</p>
  {/if}
</section>

<style>
  .screen {
    min-width: 0;
  }

  h3 {
    margin: 0 0 var(--space-1);
    font: 600 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 0 var(--space-2);
    margin: 0;
    font: 400 11px/15px var(--pv-mono);
    color: var(--fg);
  }

  dt {
    color: var(--fg-muted);
    white-space: nowrap;
  }

  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }

  .bad {
    color: var(--danger);
    font-weight: 600;
  }

  .off {
    color: var(--fg-muted);
  }

  .note {
    margin: 0;
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }
</style>
