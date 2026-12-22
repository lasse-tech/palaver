<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Channel, Member } from "../lib/api";
  import { insertIntoComposer } from "../lib/composer.svelte";
  import { t } from "../lib/i18n.svelte";
  import type { MainContext } from "../lib/main-context";
  import type { MenuItem } from "../lib/menu";
  import { settings } from "../lib/settings.svelte";
  import type { Voice } from "../lib/voice.svelte";
  import PopupMenu from "./PopupMenu.svelte";

  interface Props {
    ctx: MainContext;
    voice: Voice;
    member: Member;
    x: number;
    y: number;
    /** The open view is a text channel the user can write to. */
    canMention: boolean;
    onClose: () => void;
    onEditProfile: () => void;
    onDirect: (userId: number) => void;
    /** Opens the member dialog (roles, ban). */
    onManage: (m: Member) => void;
    /** After a moderation action. */
    onModerated: () => void;
  }

  let { ctx, voice, member: m, x, y, canMention, onClose, onEditProfile, onDirect, onManage, onModerated }: Props =
    $props();

  /** Moderation for admins and the voice channel's moderators. */
  function moderationItems(vc: Channel): MenuItem[] {
    if (!ctx.can("admin") && !ctx.canIn(vc, "moderate")) return [];
    const targets = ctx.channels.filter(
      (c) => c.kind === "voice" && c.id !== vc.id && (ctx.can("admin") || ctx.canIn(c, "moderate")),
    );
    const out: MenuItem[] = [];
    if (targets.length > 0) {
      out.push({
        label: t("member.moveTo"),
        submenu: targets.map((c) => ({
          label: c.name,
          onSelect: () => void ctx.run(() => ctx.api.moveInVoice(vc.id, m.id, c.id)).then(onModerated),
        })),
      });
    }
    const serverMuted = m.voice?.server_muted === true;
    out.push(
      {
        label: serverMuted ? t("member.serverUnmute") : t("member.serverMute"),
        onSelect: () => void ctx.run(() => ctx.api.muteInVoice(vc.id, m.id, !serverMuted)).then(onModerated),
      },
      {
        label: t("member.kick"),
        danger: true,
        onSelect: () => void ctx.run(() => ctx.api.kickFromVoice(vc.id, m.id)).then(onModerated),
      },
    );
    if (ctx.can("admin")) out.push({ label: t("member.banMenu"), danger: true, onSelect: () => { onManage(m); } });
    return out;
  }

  const items = $derived.by((): MenuItem[] => {
    const self = m.id === ctx.me.user.id;
    const out: MenuItem[] = [];
    if (self) {
      out.push({ label: t("member.editProfile"), onSelect: onEditProfile });
    } else if (canMention) {
      out.push({ label: t("member.mention"), onSelect: () => { insertIntoComposer(`@${m.display_name} `); } });
    }
    if (!ctx.me.user.pending && ctx.can("send_messages")) {
      out.push({ label: t("member.direct"), onSelect: () => { onDirect(m.id); } });
    }
    out.push({ label: t("member.copyName"), onSelect: () => void window.palaver.copyText(m.display_name) });
    const vc = m.voice ? ctx.channels.find((c) => c.id === m.voice?.channel_id) : undefined;
    if (vc && !self) {
      const mutedForMe = settings.current.mutedUsers.includes(m.id);
      out.push("separator", {
        label: mutedForMe ? t("member.unmuteForMe") : t("member.muteForMe"),
        onSelect: () => void ctx.run(() => voice.muteForMe(m.id, !mutedForMe)),
      });
      const moderation = moderationItems(vc);
      if (moderation.length > 0) out.push({ label: t("member.moderation"), danger: true, submenu: moderation });
    }
    // Admins manage themselves too (title, roles).
    if (ctx.can("admin") || (!self && vc && ctx.canIn(vc, "moderate"))) {
      out.push("separator", { label: t("member.manage"), onSelect: () => { onManage(m); } });
    }
    return out;
  });
</script>

<PopupMenu {x} {y} label={t("member.menu", { name: m.display_name })} {items} {onClose} />
