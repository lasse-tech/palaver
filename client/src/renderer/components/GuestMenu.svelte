<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Guest } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import type { MainContext } from "../lib/main-context";
  import type { MenuItem } from "../lib/menu";
  import PopupMenu from "./PopupMenu.svelte";

  // A guest's menu (#170): no profile; moderators mute or kick.

  interface Props {
    ctx: MainContext;
    guest: Guest;
    x: number;
    y: number;
    onClose: () => void;
    /** After a moderation action. */
    onModerated: () => void;
  }

  let { ctx, guest: g, x, y, onClose, onModerated }: Props = $props();

  const items = $derived.by((): MenuItem[] => {
    const out: MenuItem[] = [{ label: t("member.copyName"), onSelect: () => void window.palaver.copyText(g.display_name) }];
    const vc = ctx.channels.find((c) => c.id === g.voice.channel_id);
    if (vc && (ctx.can("admin") || ctx.canIn(vc, "moderate"))) {
      const serverMuted = g.voice.server_muted;
      out.push(
        "separator",
        {
          label: serverMuted ? t("member.serverUnmute") : t("member.serverMute"),
          onSelect: () => void ctx.run(() => ctx.api.muteGuest(vc.id, g.id, !serverMuted)).then(onModerated),
        },
        {
          label: t("member.kick"),
          danger: true,
          onSelect: () => void ctx.run(() => ctx.api.kickGuest(vc.id, g.id)).then(onModerated),
        },
      );
    }
    return out;
  });
</script>

<PopupMenu {x} {y} label={t("member.menu", { name: g.display_name })} {items} {onClose} />
