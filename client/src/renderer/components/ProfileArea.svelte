<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";

  import { statusClears, type StatusClear, type StatusSetting } from "../../shared/bridge";
  import { type Api, displayNameMax, type Presence, statusTextMax, type User } from "../lib/api";
  import { avatars, avatarLimits, avatarTextParams, checkAvatar } from "../lib/avatar.svelte";
  import { t } from "../lib/i18n.svelte";
  import { errorText } from "../lib/messages";
  import { settings } from "../lib/settings.svelte";
  import AvatarCrop from "./ui/AvatarCrop.svelte";
  import AvatarPicker from "./ui/AvatarPicker.svelte";
  import Checkbox from "./ui/Checkbox.svelte";
  import ClearInput from "./ui/ClearInput.svelte";
  import Field from "./ui/Field.svelte";
  import Notice from "./ui/Notice.svelte";
  import PresenceDot from "./ui/PresenceDot.svelte";
  import RadioList from "./ui/RadioList.svelte";
  import SettingsSection from "./ui/SettingsSection.svelte";

  // Settings › Dein Konto › Profil: what others see. Saves at once, like every setting: the status on choosing, a
  // text on leaving its field or Enter, then "✓ Gespeichert" beside its label for two seconds.

  interface Props {
    api: Api;
    user: User;
    onUserChanged: (user: User) => void;
  }

  let { api, user, onUserChanged }: Props = $props();

  const presenceOf: Record<StatusSetting, Presence> = { auto: "online", idle: "idle", dnd: "dnd", invisible: "invisible" };
  const statusOptions = $derived<{ value: StatusSetting; label: string }[]>([
    { value: "auto", label: t("status.auto") },
    { value: "idle", label: t("status.idle") },
    { value: "dnd", label: t("status.dnd") },
    { value: "invisible", label: t("status.invisible") },
  ]);
  const status = $derived(settings.current.status);
  const statusLabel = $derived(statusOptions.find((o) => o.value === status)?.label ?? "");

  const clearLabels: Record<StatusClear, Parameters<typeof t>[0]> = {
    never: "profile.clearNever",
    "1h": "profile.clear1h",
    "4h": "profile.clear4h",
    today: "profile.clearToday",
    week: "profile.clearWeek",
  };

  /** When a line set now clears itself; null: it stays. */
  function expiry(clear: StatusClear): Date | null {
    const now = new Date();
    switch (clear) {
      case "never":
        return null;
      case "1h":
        return new Date(now.getTime() + 3600_000);
      case "4h":
        return new Date(now.getTime() + 4 * 3600_000);
      case "today":
        // The coming local midnight.
        return new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
      case "week":
        return new Date(now.getTime() + 7 * 24 * 3600_000);
    }
  }

  // ---- Picture ----
  let upload = $state<HTMLInputElement>();
  let camera = $state<HTMLInputElement>();
  let pictureBusy = $state(false);
  let pictureError = $state("");
  /** A chosen picture waiting for its crop. */
  let cropping = $state<File | null>(null);
  const src = $derived(avatars.url(api, user.id, user.avatar_version));
  /** Phones take a photo: Android's file chooser opens the camera for a capture input. */
  const canTakePhoto = window.palaver.platform === "android";

  async function picture(action: () => Promise<User>): Promise<void> {
    pictureBusy = true;
    pictureError = "";
    try {
      onUserChanged(await action());
    } catch (err) {
      pictureError = errorText(err);
    } finally {
      pictureBusy = false;
    }
  }

  async function picked(e: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = "";
    if (!file) return;
    const problem = await checkAvatar(file);
    if (problem) {
      pictureError = t(problem, avatarTextParams);
      return;
    }
    pictureError = "";
    cropping = file;
  }

  // ---- Texts that save themselves ----
  /** Shows "✓ Gespeichert" for two seconds. */
  function flash(set: (on: boolean) => void): void {
    set(true);
    setTimeout(() => {
      set(false);
    }, 2000);
  }

  let name = $state(untrack(() => user.display_name));
  let nameSaved = $state(false);
  let nameError = $state("");

  async function saveName(value: string): Promise<void> {
    // Empty: the username stands for the name.
    const next = value.trim() || user.username;
    if (next === user.display_name) {
      name = next;
      nameError = "";
      return;
    }
    try {
      const updated = await api.setDisplayName(next);
      name = updated.display_name;
      nameError = "";
      onUserChanged(updated);
      flash((on) => (nameSaved = on));
    } catch (err) {
      nameError = errorText(err);
    }
  }

  // Title given by an admin, else a role's name.
  const ownTitle = $derived([user.title, user.role_title].find((x) => x !== undefined && x !== "") ?? "");
  let titleError = $state("");

  async function setHideTitle(hide: boolean): Promise<void> {
    try {
      onUserChanged(await api.setHideTitle(hide));
      titleError = "";
    } catch (err) {
      titleError = errorText(err);
    }
  }

  let text = $state(untrack(() => user.status_text));
  let textSaved = $state(false);
  let textError = $state("");

  async function saveText(value: string, force = false): Promise<void> {
    const next = value.trim();
    if (next === user.status_text && !force) {
      text = next;
      textError = "";
      return;
    }
    try {
      const updated = await api.setStatusText(next, next ? expiry(settings.current.statusClear) : null);
      text = updated.status_text;
      textError = "";
      onUserChanged(updated);
      flash((on) => (textSaved = on));
    } catch (err) {
      textError = errorText(err);
    }
  }

  function setClear(e: Event & { currentTarget: HTMLSelectElement }): void {
    void settings.update({ statusClear: e.currentTarget.value as StatusClear });
    // The line set already clears the new way.
    if (user.status_text) void saveText(user.status_text, true);
  }
</script>

<div class="pv-profhead">
  <AvatarPicker
    name={user.display_name}
    {src}
    busy={pictureBusy}
    hint={t("profile.hint", avatarTextParams)}
    onTakePhoto={canTakePhoto ? () => camera?.click() : undefined}
    onUpload={() => upload?.click()}
    onRemove={() => void picture(() => api.deleteAvatar())}
  />
  <div class="pv-profhead__names">
    <span class="pv-profhead__name">{user.display_name}</span>
    <span class="pv-profhead__user">@{user.username}</span>
    <span class="pv-profhead__presence"
      ><PresenceDot presence={presenceOf[status]} />{statusLabel}{user.status_text ? ` · ${user.status_text}` : ""}</span
    >
  </div>
</div>
<input bind:this={upload} type="file" accept={avatarLimits.types.join(",")} hidden onchange={picked} />
<input bind:this={camera} type="file" accept="image/*" capture="user" hidden onchange={picked} />
{#if pictureError}<Notice tone="warning">{pictureError}</Notice>{/if}
{#if cropping}
  <AvatarCrop
    file={cropping}
    onCancel={() => (cropping = null)}
    onDone={(cropped: File) => {
      cropping = null;
      void picture(() => api.setAvatar(cropped));
    }}
  />
{/if}

<SettingsSection title={t("profile.secName")}>
  <Field
    id="profile-name"
    label={t("profile.displayName")}
    hint={t("profile.displayNameHint", { max: displayNameMax })}
    error={nameError}
    counter={{ value: name.length, max: displayNameMax }}
    saved={nameSaved}
  >
    <ClearInput
      id="profile-name"
      bind:value={name}
      maxlength={displayNameMax}
      placeholder={user.username}
      autocomplete="nickname"
      invalid={nameError !== ""}
      describedby={nameError ? "profile-name-error" : "profile-name-hint"}
      onCommit={(v: string) => void saveName(v)}
    />
  </Field>
  {#if ownTitle}
    <Checkbox
      label={t("profile.showTitle", { title: ownTitle })}
      checked={!user.hide_title}
      onchange={(on: boolean) => void setHideTitle(!on)}
    />
    {#if titleError}<Notice tone="warning">{titleError}</Notice>{/if}
  {/if}
</SettingsSection>

<SettingsSection title={t("profile.status")}>
  <RadioList
    label={t("profile.status")}
    name="profile-status"
    options={statusOptions}
    value={status}
    onChange={(v: StatusSetting) => void settings.update({ status: v })}
  >
    {#snippet lead(v: StatusSetting)}<PresenceDot presence={presenceOf[v]} />{/snippet}
  </RadioList>
  <Field
    id="profile-status-text"
    label={t("profile.statusText")}
    hint={t("profile.statusTextHint", { max: statusTextMax })}
    error={textError}
    optional
    counter={{ value: text.length, max: statusTextMax }}
    saved={textSaved}
  >
    <ClearInput
      id="profile-status-text"
      bind:value={text}
      maxlength={statusTextMax}
      placeholder={t("profile.statusTextPlaceholder")}
      invalid={textError !== ""}
      describedby={textError ? "profile-status-text-error" : "profile-status-text-hint"}
      onCommit={(v: string) => void saveText(v)}
    />
  </Field>
  {#if user.status_text}
    <Field id="profile-status-clear" label={t("profile.clearAfter")}>
      <select id="profile-status-clear" value={settings.current.statusClear} onchange={setClear}>
        {#each statusClears as c (c)}
          <option value={c}>{t(clearLabels[c])}</option>
        {/each}
      </select>
    </Field>
  {/if}
</SettingsSection>
