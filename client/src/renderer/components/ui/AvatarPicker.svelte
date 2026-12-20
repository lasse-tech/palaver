<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";
  import type { MenuItem, SheetItem } from "../../lib/menu";
  import { sheetLayout } from "../../lib/motion";
  import ActionSheet from "./ActionSheet.svelte";
  import Avatar from "./Avatar.svelte";
  import ContextMenu from "./ContextMenu.svelte";
  import Icon from "./Icon.svelte";

  // Design-system AvatarPicker: the own picture is the button, a camera badge says it can be changed. A context menu
  // on the desktop, an action sheet on a touch phone; the picture's rules stand on top of either.

  interface Props {
    name: string;
    src?: string | undefined;
    /** Uploading: a spinner over the picture. */
    busy?: boolean;
    /** What a picture must be, shown before choosing. */
    hint: string;
    /** Offers "Foto aufnehmen" (phones with a camera). */
    onTakePhoto?: (() => void) | undefined;
    onUpload: () => void;
    onRemove: () => void;
  }

  let { name, src, busy = false, hint, onTakePhoto, onUpload, onRemove }: Props = $props();

  let button = $state<HTMLButtonElement>();
  let menu = $state<{ x: number; y: number } | null>(null);
  let sheet = $state(false);

  function open(): void {
    if (sheetLayout.current) {
      sheet = true;
      return;
    }
    const r = button?.getBoundingClientRect();
    if (r) menu = { x: r.left, y: r.bottom + 6 };
  }

  const sheetItems = $derived<SheetItem[]>([
    ...(onTakePhoto ? [{ label: t("profile.takePhoto"), icon: "camera" as const, onSelect: onTakePhoto }] : []),
    { label: t(onTakePhoto ? "profile.choosePhoto" : "profile.uploadPicture"), icon: "image", onSelect: onUpload },
    ...(src ? [{ separator: true as const }, { label: t("profile.remove"), icon: "trash" as const, danger: true, onSelect: onRemove }] : []),
  ]);

  const menuItems = $derived<MenuItem[]>([
    { note: hint },
    { label: t("profile.uploadPicture"), icon: "image", onSelect: onUpload },
    ...(src ? (["separator", { label: t("profile.remove"), icon: "trash", danger: true, onSelect: onRemove }] satisfies MenuItem[]) : []),
  ]);
</script>

<div class="pv-avpick">
  <button
    bind:this={button}
    type="button"
    class="pv-avpick__btn"
    aria-haspopup="menu"
    aria-expanded={menu !== null || sheet}
    aria-label={t("profile.changePicture")}
    disabled={busy}
    onclick={open}
  >
    <Avatar {name} {src} size="xl" />
    {#if busy}<span class="pv-avpick__busy"><span class="pv-spinner" aria-hidden="true"></span></span>{/if}
    <span class="pv-avpick__badge" aria-hidden="true"><Icon name="camera" size={16} /></span>
  </button>
</div>

{#if menu}
  <ContextMenu
    x={menu.x}
    y={menu.y}
    label={t("profile.picture")}
    items={menuItems}
    onClose={() => {
      menu = null;
      button?.focus();
    }}
  />
{/if}
{#if sheet}
  <ActionSheet
    title={t("profile.picture")}
    label={t("profile.picture")}
    lead={hint}
    items={sheetItems}
    onClose={() => (sheet = false)}
  />
{/if}
