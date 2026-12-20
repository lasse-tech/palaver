<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { hidePreview, previewHidden } from "../lib/hidden-previews.svelte";
  import { t } from "../lib/i18n.svelte";
  import { decodeMentions, type Mentionable } from "../lib/markup";
  import type { SheetItem } from "../lib/menu";
  import { plain, quickReactions, type Shown } from "../lib/timeline";
  import ActionSheet from "./ui/ActionSheet.svelte";

  // Touch (#55): a message's actions as a bottom sheet on long press.

  interface Props {
    m: Shown;
    /** Server of the message (hidden previews are kept per server). */
    server: string;
    meId: number;
    members: Mentionable[];
    canSend: boolean;
    canReact: boolean;
    canModerate: boolean;
    canForward: boolean;
    onReply: () => void;
    onForward: () => void;
    onEdit: (text: string) => void;
    onDelete: () => void;
    onReact: (emoji: string) => void;
    onCopied: () => void;
    onClose: () => void;
  }

  let {
    m,
    server,
    meId,
    members,
    canSend,
    canReact,
    canModerate,
    canForward,
    onReply,
    onForward,
    onEdit,
    onDelete,
    onReact,
    onCopied,
    onClose,
  }: Props = $props();

  function items(): SheetItem[] {
    const own = m.author?.id === meId;
    const out: SheetItem[] = [];
    if (canSend) out.push({ label: t("text.reply"), icon: "reply", onSelect: onReply });
    if (m.text !== null && canForward) out.push({ label: t("text.forward"), icon: "forward", onSelect: onForward });
    const text = m.text;
    if (text !== null) {
      out.push({
        label: t("text.copyText"),
        icon: "copy",
        onSelect: () => {
          void window.palaver.copyText(plain(text, members, meId)).then(onCopied);
        },
      });
    }
    if (m.preview) {
      const off = previewHidden(server, m.id);
      out.push({
        label: t(off ? "text.previewShow" : "text.previewHide"),
        icon: off ? "eye" : "eye-off",
        onSelect: () => {
          hidePreview(server, m.id, !off);
        },
      });
    }
    if (own && text !== null) {
      out.push({
        label: t("text.edit"),
        icon: "pencil",
        onSelect: () => {
          onEdit(decodeMentions(text, members, null));
        },
      });
    }
    if (own || canModerate) {
      out.push({ separator: true }, { label: t("text.deleteMessage"), icon: "trash", danger: true, onSelect: onDelete });
    }
    return out;
  }
</script>

<ActionSheet
  label={t("text.messageOf", { name: m.author?.display_name ?? t("text.deleted") })}
  items={items()}
  reactions={canReact ? quickReactions() : []}
  {onReact}
  {onClose}
/>
