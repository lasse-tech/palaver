<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Channel } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import Modal from "./Modal.svelte";
  import Icon from "./ui/Icon.svelte";
  import EmojiText from "./ui/EmojiText.svelte";

  interface Props {
    /** Writable encrypted channels, without the current one. */
    targets: Channel[];
    busy: boolean;
    error: string;
    onPick: (target: Channel) => void;
    onClose: () => void;
  }

  let { targets, busy, error, onPick, onClose }: Props = $props();
</script>

<Modal title={t("text.forwardTitle")} {onClose}>
  {#if targets.length === 0}
    <p class="lead">{t("text.forwardNone")}</p>
  {:else}
    <ul>
      {#each targets as c (c.id)}
        <li>
          <button
            type="button"
            class="pv-channel"
            disabled={busy}
            onclick={() => {
              onPick(c);
            }}
          >
            <Icon name="hash" size={18} />
            <span class="pv-channel__name"><EmojiText text={c.name} /></span>
            <Icon name="lock" size={14} class="pv-channel__lock" />
          </button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--ghost" onclick={onClose}>{t("common.cancel")}</button>
  {/snippet}
</Modal>

<style>
  .lead {
    margin: 0;
    font: 400 var(--pv-ts-label) var(--pv-sans);
    color: var(--fg-muted);
  }

  ul {
    list-style: none;
    /* Room for focus rings. */
    margin: -4px;
    padding: 4px;
    max-height: 320px;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
</style>
