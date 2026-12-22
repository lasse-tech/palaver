<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api, DirectCall, Member } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { t } from "../lib/i18n.svelte";
  import { portal } from "../lib/portal";
  import Avatar from "./ui/Avatar.svelte";
  import Icon from "./ui/Icon.svelte";

  // Design system IncomingCall: decline, answer, answer with video.

  interface Props {
    api: Api;
    call: DirectCall;
    caller: Member | undefined;
    /** Server name when several are signed in. */
    serverName: string;
    canCamera: boolean;
    onAccept: (camera: boolean) => void;
    onDecline: () => void;
  }

  let { api, call, caller, serverName, canCamera, onAccept, onDecline }: Props = $props();

  const name = $derived(caller?.display_name ?? "");
  const what = $derived(call.video ? t("call.incomingVideo") : t("call.incoming"));
</script>

<div class="pv-ring" use:portal role="alertdialog" aria-labelledby="ring-{call.channel_id}" aria-describedby="ring-what-{call.channel_id}">
  <Avatar name={name} src={caller ? avatars.url(api, caller.id, caller.avatar_version) : undefined} size="xl" />
  <div class="pv-ring__who" id="ring-{call.channel_id}">{name}</div>
  <div class="pv-ring__what" id="ring-what-{call.channel_id}">{serverName ? `${what} · ${serverName}` : what}</div>
  <div class="pv-ring__actions">
    <span class="pv-ring__action">
      <button type="button" class="pv-ring__btn pv-ring__btn--decline" aria-label={t("call.decline")} onclick={onDecline}>
        <Icon name="phone-off" size={24} />
      </button>
      {t("call.decline")}
    </span>
    <span class="pv-ring__action">
      <button type="button" class="pv-ring__btn" aria-label={t("call.accept")} onclick={() => { onAccept(false); }}>
        <Icon name="phone" size={24} />
      </button>
      {t("call.accept")}
    </span>
    {#if canCamera}
      <span class="pv-ring__action">
        <button type="button" class="pv-ring__btn" aria-label={t("call.acceptVideo")} onclick={() => { onAccept(true); }}>
          <Icon name="video" size={24} />
        </button>
        {t("call.acceptVideo")}
      </span>
    {/if}
  </div>
</div>
