<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { dateTime } from "../lib/format";
  import { t } from "../lib/i18n.svelte";
  import { type Mentionable, parse } from "../lib/markup";
  import type { MotdView } from "../lib/motd.svelte";
  import { signatureHint, signatureLabel } from "../lib/timeline";
  import MessageText from "./MessageText.svelte";
  import Icon from "./ui/Icon.svelte";

  interface Props {
    motd: MotdView;
    meId: number;
    members: Mentionable[];
    encrypted: boolean;
    canEdit: boolean;
    /** Waits for confirmation: confirm instead of hide. */
    pending: boolean;
    onEdit: () => void;
    onAck: (rev: number) => void;
    onHide: () => void;
  }

  let { motd, meId, members, encrypted, canEdit, pending, onEdit, onAck, onHide }: Props = $props();
</script>

<div class="motd" role="note" aria-label={t("motd.title")}>
  <div class="motd-head">
    <span class="overline">{t("motd.title")}</span>
    <span class="motd-meta">
      {t("motd.by", { name: motd.author?.display_name ?? t("text.deleted"), at: dateTime(new Date(motd.updatedAt)) })}
    </span>
    {#if encrypted && motd.signature !== "valid"}
      <span class={["signature", motd.signature === "invalid" && "bad"]} title={t(signatureHint[motd.signature])}>
        {t(signatureLabel[motd.signature])}
      </span>
    {/if}
    <span class="motd-actions">
      {#if canEdit}
        <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={onEdit}>
          {t("motd.edit")}
        </button>
      {/if}
      {#if pending}
        {@const rev = motd.rev}
        <button
          type="button"
          class="pv-btn pv-btn--primary pv-btn--sm"
          onclick={() => {
            onAck(rev);
          }}
        >
          {t("motd.ack")}
        </button>
      {:else}
        <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={onHide}>
          {t("motd.hide")}
        </button>
      {/if}
    </span>
  </div>
  {#if motd.text !== null}
    <div class="pv-msg__body">
      <MessageText blocks={parse(motd.text, members, meId).blocks} />
    </div>
  {:else}
    <div class="pv-msg__body locked"><Icon name="lock" size={14} /> {t("text.locked")}</div>
  {/if}
</div>

<style>
  /* highlighted card above the timeline */
  .motd {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    max-height: 40%;
    overflow: auto;
    flex-shrink: 0;
    padding: var(--space-3);
    border: 1px solid var(--line);
    border-left: 3px solid var(--brass);
    border-radius: var(--pv-radius-md);
    background: var(--brass-tint);
  }

  .motd-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }

  .motd-meta {
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }

  .motd-actions {
    display: flex;
    gap: 2px;
    margin-left: auto;
  }

  .pv-msg__body {
    white-space: pre-wrap;
  }

  .signature {
    margin-left: var(--space-1);
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-subtle);
  }

  .signature.bad {
    font-weight: 600;
    color: var(--live);
  }

  .locked {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    color: var(--fg-muted);
    font-style: italic;
  }
</style>
