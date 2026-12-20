<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Channel } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import type { MainContext } from "../lib/main-context";
  import type { MenuItem } from "../lib/menu";
  import type { Voice } from "../lib/voice.svelte";
  import PopupMenu from "./PopupMenu.svelte";

  interface Props {
    ctx: MainContext;
    voice: Voice;
    channel: Channel;
    x: number;
    y: number;
    onClose: () => void;
    onJoin: (c: Channel) => void;
    onLeave: () => void;
    onOpenChat: (c: Channel) => void;
    onMarkRead: (c: Channel) => Promise<void>;
    onEdit: (c: Channel) => void;
    onDelete: (c: Channel) => void;
  }

  let { ctx, voice, channel: c, x, y, onClose, onJoin, onLeave, onOpenChat, onMarkRead, onEdit, onDelete }: Props =
    $props();

  const items = $derived.by((): MenuItem[] => {
    const out: MenuItem[] = [];
    if (c.kind === "voice") {
      if (voice.channel?.id === c.id) out.push({ label: t("voice.leave"), onSelect: onLeave });
      else if (ctx.canIn(c, "connect"))
        out.push({ label: t("channel.join"), disabled: voice.connecting, onSelect: () => { onJoin(c); } });
      if (!ctx.me.user.pending) out.push({ label: t("channel.openChat"), onSelect: () => { onOpenChat(c); } });
    }
    if ((c.last_message_id ?? 0) > (c.last_read_id ?? 0)) {
      out.push({ label: t("channel.markRead"), onSelect: () => void ctx.run(() => onMarkRead(c)) });
    }
    out.push({ label: t("channel.copyName"), onSelect: () => void window.palaver.copyText(c.name) });
    if (ctx.can("manage_channels")) {
      out.push("separator", { label: t("channel.edit"), onSelect: () => { onEdit(c); } });
      if (!c.landing) {
        out.push({ label: t("channel.deleteMenu"), danger: true, onSelect: () => { onDelete(c); } });
      }
    }
    return out;
  });
</script>

<PopupMenu {x} {y} label={t("channel.menu", { name: c.name })} {items} {onClose} />
