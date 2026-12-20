<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";

  import {
    passwordLength,
    passwordProblem,
    type PreparedKeys,
    prepareKeys,
    recover,
    register,
    type SignedIn,
    signIn,
    usernameFrom,
    usernameProblem,
  } from "../lib/account";
  import { Api, ApiError, hostOf, normalizeServer } from "../lib/api";
  import type { RegistrationRules } from "../lib/api-types";
  import { claimJoin, parseJoinCode } from "../lib/device-link";
  import { localNetwork } from "../lib/local-network.svelte";
  import { t } from "../lib/i18n.svelte";
  import { checkRequired, stillMissing } from "../lib/forms";
  import { errorText } from "../lib/messages";
  import { signInWindow } from "../lib/windowshape";
  import About from "./About.svelte";
  import BackupKeys from "./BackupKeys.svelte";
  import Modal from "./Modal.svelte";
  import Field from "./ui/Field.svelte";
  import IconButton from "./ui/IconButton.svelte";
  import LegalLinks from "./ui/LegalLinks.svelte";
  import ListRow from "./ui/ListRow.svelte";
  import Logo from "./ui/Logo.svelte";
  import Notice from "./ui/Notice.svelte";
  import PasswordInput from "./ui/PasswordInput.svelte";
  import PoweredBy from "./ui/PoweredBy.svelte";
  import QrSignIn from "./QrSignIn.svelte";
  import Screen from "./ui/Screen.svelte";

  interface Props {
    server: string;
    /** password: set for accounts without keys yet. */
    onLoggedIn: (session: SignedIn) => Promise<void>;
    /** Adding another server (#135): back to the app; the window keeps its size. */
    onCancel?: (() => void) | undefined;
  }

  let { server, onLoggedIn, onCancel }: Props = $props();

  let mode = $state<"login" | "register" | "recover">("login");
  /** Registration step: form, then backup keys. */
  let step = $state<"form" | "backup">("form");
  let prepared = $state<PreparedKeys | null>(null);
  let preparedFor = "";
  let backupKey = $state("");
  // Web client: fixed server, no field; else seeded once from the prop.
  const fixedServer = window.palaver.server;
  let serverInput = $state(untrack(() => fixedServer ?? server));
  let username = $state("");
  let displayName = $state("");
  let password = $state("");
  /** Password repetition for a new password. */
  let repeat = $state("");
  let invite = $state("");
  let busy = $state(false);
  let error = $state("");
  /** New password submitted; show its problems at the field. */
  let passwordChecked = $state(false);
  /** Required fields left empty (#13). */
  let missing = $state(false);
  let dialog = $state<"about" | "settings" | null>(null);
  /** Server sign-up rules and legal links; null: unknown. */
  let policy = $state<RegistrationRules | null>(null);
  /** Consent to the server's privacy policy; asked again when its address changes. */
  const privacyUrl = $derived(policy?.privacy_url ?? "");
  let acceptedUrl = $state("");
  const privacyAccepted = $derived(privacyUrl !== "" && acceptedUrl === privacyUrl);

  // Fetch sign-up rules once the address settles.
  $effect(() => {
    if (!serverInput.trim()) {
      policy = null;
      return;
    }
    const api = new Api(normalizeServer(serverInput));
    let current = true;
    const timer = setTimeout(() => {
      api
        .registration()
        .then((p) => {
          if (current) policy = p;
        })
        .catch(() => {
          // Unknown: invite field stays required.
          if (current) policy = null;
        });
    }, 400);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  });

  // Desktop: sign-in window.
  $effect(() => {
    if (!onCancel) signInWindow();
  });

  const url = $derived(serverInput.trim() ? normalizeServer(serverInput) : "");
  /** Server without scheme. */
  const host = $derived(url.replace(/^https?:\/\//, ""));

  /** Server row subtitle. */
  const serverSummary = $derived.by(() => {
    if (!url) return t("login.serverNone");
    const parts = [url.startsWith("https://") ? t("login.serverEncrypted") : t("login.serverPlain")];
    if (mode === "register" && policy) parts.push(policy.open ? t("login.serverOpen") : t("login.serverInvite"));
    return parts.join(" · ");
  });

  const title = $derived(
    mode === "recover" ? t("login.recoverTitle") : mode === "register" ? t("login.createAccount") : t("login.signIn"),
  );

  /** New password problem (register, recover). */
  const passwordError = $derived.by(() => {
    const problem = passwordChecked && mode !== "login" ? passwordProblem(password) : null;
    if (!problem) return "";
    return t(problem === "short" ? "login.passwordTooShort" : "login.passwordTooLong", passwordLength);
  });
  /** Repetition mismatch, once the password is fine. */
  const repeatError = $derived(
    passwordChecked && mode !== "login" && !passwordError && repeat !== password ? t("login.passwordMismatch") : "",
  );

  /** Registration: username typed by hand; no suggestions (#126). */
  let usernameEdited = $state(false);
  /** Registration: server errors per field (#127); cleared on change. */
  const noFieldErrors = { username: "", display: "", invite: "" };
  let fieldErrors = $state({ ...noFieldErrors });

  // Registration: username suggestion from the display name, then a free variant from the server (with a usable
  // invite, or on servers with open registration).
  $effect(() => {
    const name = displayName.trim();
    const code = invite.trim();
    if (mode !== "register" || !name || untrack(() => usernameEdited)) return;
    untrack(() => {
      username = usernameFrom(name);
      fieldErrors = { ...fieldErrors, username: "" };
    });
    if (!url) return;
    const api = new Api(url);
    let current = true;
    const timer = setTimeout(() => {
      api
        .suggestUsername(name, code)
        .then((s) => {
          if (current && !usernameEdited) {
            username = s.username;
            fieldErrors = { ...fieldErrors, username: "" };
          }
        })
        .catch((err: unknown) => {
          // No suggestion; without an invite that is expected.
          if (!(err instanceof ApiError && (err.code === "invite_required" || err.code === "invalid_invite"))) {
            console.warn("username suggestion", err);
          }
        });
    }, 600);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  });

  /** Username rule violation, shown while typing. */
  const usernameError = $derived.by(() => {
    if (mode !== "register") return "";
    if (fieldErrors.username) return fieldErrors.username;
    if (!username) return "";
    const problem = usernameProblem(username);
    return problem === null ? "" : t(problem === "length" ? "login.usernameLength" : "login.usernameChars");
  });

  /** Shows a registration error at its field (focused); returns whether it was a field's. */
  function signUpProblem(err: unknown): boolean {
    const code = err instanceof ApiError ? err.code : "";
    const text = errorText(err);
    const field =
      code === "invalid_username" || code === "username_taken"
        ? "username"
        : code === "invalid_display_name" || code === "display_name_taken"
          ? "display"
          : code === "invalid_invite" || code === "invite_required"
            ? "invite"
            : null;
    if (field === null) return false;
    fieldErrors = { ...fieldErrors, [field]: text };
    requestAnimationFrame(() => {
      document.getElementById(`login-${field}`)?.focus();
    });
    return true;
  }

  /** "Server wechseln" input, checked before use. */
  let picking = $state(false);
  /** Sign-in by QR code, offered where the device cannot scan one itself (lib/device-link.ts). */
  let qr = $state(false);
  const offersQr = !window.palaver.scanQrCode;

  /** Phone: scans the code another signed-in device shows (lib/device-link.ts) and is signed in by it. */
  async function scanJoin(): Promise<void> {
    const scan = window.palaver.scanQrCode;
    if (!scan) return;
    error = "";
    const text = await scan();
    if (text === null) return;
    const code = parseJoinCode(text);
    if (!code) {
      error = t("error.joinCode");
      return;
    }
    busy = true;
    try {
      await localNetwork.ensure([hostOf(code.server)]);
      await onLoggedIn(await claimJoin(code));
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
  /** The QR code was asked for before a server was chosen: show it once one is. */
  let qrAfterPick = false;
  let candidate = $state("");
  let checking = $state(false);
  let pickError = $state("");

  function signInByQr(): void {
    if (url) {
      qr = true;
      return;
    }
    qrAfterPick = true;
    pickServer();
  }

  function pickServer(): void {
    candidate = serverInput;
    pickError = "";
    picking = true;
  }

  async function connect(): Promise<void> {
    if (!candidate.trim()) {
      pickError = t("form.required");
      return;
    }
    checking = true;
    pickError = "";
    try {
      const address = normalizeServer(candidate);
      await localNetwork.ensure([hostOf(address)]);
      // Any palaverd answer suffices.
      await new Api(address).registration();
      serverInput = candidate.trim();
      picking = false;
      qr = qrAfterPick;
      qrAfterPick = false;
    } catch (err) {
      pickError = errorText(err);
    } finally {
      checking = false;
    }
  }

  function setMode(next: "login" | "register" | "recover"): void {
    mode = next;
    error = "";
    fieldErrors = { ...noFieldErrors };
    missing = false;
    passwordChecked = false;
    // Clear empty-field marks.
    for (const field of document.querySelectorAll(".pv-screen [aria-invalid]")) field.removeAttribute("aria-invalid");
  }

  async function submit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    error = "";
    // Trim the username (#123).
    username = username.trim();
    // No server yet: pick one first.
    if (!url) {
      pickServer();
      return;
    }
    const form = e.currentTarget as HTMLFormElement;
    if (mode !== "login") passwordChecked = true;
    missing = !checkRequired(form);
    if (missing) {
      showNotice(form);
      return;
    }
    if (mode === "register" && usernameError) {
      document.getElementById("login-username")?.focus();
      return;
    }
    if (mode !== "login" && (passwordProblem(password) || password !== repeat)) {
      document.getElementById(passwordProblem(password) ? "login-password" : "login-repeat")?.focus();
      return;
    }
    busy = true;
    try {
      await localNetwork.ensure([hostOf(url)]);
      if (mode === "login") {
        await onLoggedIn(await signIn(url, username, password));
      } else if (mode === "recover") {
        await onLoggedIn(await recover(url, username, backupKey, password));
      } else {
        // Check registration before creating keys (#124).
        try {
          await new Api(url).checkRegistration(invite.trim(), username, displayName, privacyAccepted);
        } catch (err) {
          if (signUpProblem(err)) return;
          throw err;
        }
        // Keys once per password.
        if (!prepared || preparedFor !== password) {
          prepared = await prepareKeys(password);
          preparedFor = password;
        }
        step = "backup";
      }
    } catch (err) {
      error = errorText(err);
      showNotice(form);
    } finally {
      busy = false;
    }
  }

  /** Scrolls the notices above the form into view. */
  function showNotice(form: HTMLFormElement): void {
    form.querySelector(".pv-screen__body")?.scrollTo({ top: 0 });
  }

  /** Registration after the backup keys are secured. */
  async function finishRegistration(): Promise<void> {
    const keys = prepared;
    if (!keys) return;
    busy = true;
    error = "";
    try {
      const res = await register(url, invite.trim(), username, displayName, keys, privacyAccepted);
      const api = new Api(url).withToken(res.token);
      await onLoggedIn({ api, token: res.token, identity: keys.identity });
    } catch (err) {
      // Account not created (#124).
      error = t("login.notCreated", { reason: errorText(err) });
      // Form problems: back to the form, keys kept.
      if (err instanceof ApiError && err.code !== "network" && err.code !== "internal") {
        step = "form";
        if (signUpProblem(err)) error = "";
      }
    } finally {
      busy = false;
    }
  }
</script>

{#snippet head()}<Logo size={28} />{/snippet}

{#snippet gear()}
  {#if window.palaver.scanQrCode}
    <IconButton icon="qr-code" size="sm" label={t("login.scan")} disabled={busy} onclick={() => void scanJoin()} />
  {/if}
  <IconButton icon="sliders" size="sm" label={t("common.settings")} onclick={() => (dialog = "settings")} />
  {#if onCancel}<IconButton icon="x" size="sm" label={t("common.cancel")} onclick={onCancel} />{/if}
{/snippet}


<!-- Sign-in: one type step below the design system's forms. -->
<div class="signin">
{#if mode === "register" && step === "backup" && prepared}
  <Screen {title} caption={host ? t("login.serverAt", { server: host }) : undefined} leading={head} actions={gear}>
    <BackupKeys
      keys={prepared.backupKeys}
      {username}
      server={url}
      finishLabel={t("backup.finishRegister")}
      {busy}
      {error}
      onFinish={finishRegistration}
      onBack={() => {
        step = "form";
        error = "";
      }}
    />
    {#snippet footer()}<LegalLinks rules={policy} />{/snippet}
  </Screen>
{:else}
  <Screen
    {title}
    caption={host ? t("login.serverAt", { server: host }) : undefined}
    leading={head}
    actions={gear}
    onsubmit={(e: SubmitEvent) => void submit(e)}
    oninput={(e: Event & { currentTarget: HTMLFormElement }) => (missing = missing && stillMissing(e.currentTarget))}
  >
    {#if fixedServer}<PoweredBy />{/if}
    {#if mode !== "recover"}
      <div class="pv-seg" role="tablist" aria-label={t("login.modes")}>
        <button
          type="button"
          role="tab"
          aria-selected={mode === "login"}
          class={["pv-seg__opt", mode === "login" && "pv-seg__opt--on"]}
          onclick={() => {
            setMode("login");
          }}>{t("login.signIn")}</button
        >
        <button
          type="button"
          role="tab"
          aria-selected={mode === "register"}
          class={["pv-seg__opt", mode === "register" && "pv-seg__opt--on"]}
          onclick={() => {
            setMode("register");
          }}>{t("login.register")}</button
        >
      </div>
    {/if}

    {#if missing}<Notice tone="warning">{t("form.required")}</Notice>{/if}
    {#if error}<Notice tone="warning">{error}</Notice>{/if}

    <div class="pv-form">
      <ListRow
        boxed
        icon={url.startsWith("https://") ? "lock" : "server"}
        label={host || t("login.serverChoose")}
        summary={serverSummary}
        onclick={fixedServer ? undefined : pickServer}
      />
      {#if mode === "register"}
        <!-- Display name first (#126). -->
          <Field id="login-display" label={t("login.displayName")} hint={t("login.displayNameHint")} error={fieldErrors.display}>
            <input
              id="login-display"
              class="pv-input"
              bind:value={displayName}
              maxlength="32"
              required
              autocomplete="nickname"
              aria-invalid={fieldErrors.display ? "true" : undefined}
              aria-describedby={fieldErrors.display ? "login-display-error" : "login-display-hint"}
              oninput={() => (fieldErrors = { ...fieldErrors, display: "" })}
            />
          </Field>
          <Field id="login-username" label={t("login.username")} hint={t("login.usernameHint")} error={usernameError}>
            <input
              id="login-username"
              class="pv-input"
              bind:value={username}
              required
              maxlength="32"
              autocomplete="username"
              spellcheck="false"
              autocapitalize="none"
              aria-invalid={usernameError ? "true" : undefined}
              aria-describedby={usernameError ? "login-username-error" : "login-username-hint"}
              oninput={() => {
                // Empty: suggestions resume.
                usernameEdited = username !== "";
                fieldErrors = { ...fieldErrors, username: "" };
              }}
            />
          </Field>
      {:else}
        <Field id="login-username" label={t("login.username")}>
          <input id="login-username" class="pv-input" bind:value={username} required autocomplete="username" spellcheck="false" autocapitalize="none" />
        </Field>
      {/if}
      {#if mode === "recover"}
        <Field id="login-backup" label={t("login.backupKey")} hint={t("login.backupKeyHint")}>
          <input id="login-backup" class="pv-input mono" bind:value={backupKey} required autocomplete="off" spellcheck="false" autocapitalize="none" aria-describedby="login-backup-hint" />
        </Field>
      {/if}
      {#if mode === "login"}
        <Field id="login-password" label={t("login.password")}>
          <PasswordInput id="login-password" bind:value={password} required autocomplete="current-password" />
        </Field>
      {:else}
          <Field
            id="login-password"
            label={mode === "recover" ? t("login.newPassword") : t("login.password")}
            hint={t("login.passwordHint", passwordLength)}
            error={passwordError}
          >
            <PasswordInput
              id="login-password"
              bind:value={password}
              required
              autocomplete="new-password"
              invalid={passwordError !== ""}
              describedby={passwordError ? "login-password-error" : "login-password-hint"}
            />
          </Field>
          <Field id="login-repeat" label={t("login.passwordRepeat")} error={repeatError}>
            <PasswordInput
              id="login-repeat"
              bind:value={repeat}
              required
              autocomplete="new-password"
              invalid={repeatError !== ""}
              describedby={repeatError ? "login-repeat-error" : undefined}
            />
          </Field>
      {/if}
      {#if mode === "register"}
        <Field
          id="login-invite"
          label={t("login.invite")}
          error={fieldErrors.invite}
          optional={policy?.open ?? false}
        >
          <input
            id="login-invite"
            class="pv-input mono"
            bind:value={invite}
            required={!policy?.open}
            autocomplete="off"
            spellcheck="false"
            autocapitalize="none"
            aria-invalid={fieldErrors.invite ? "true" : undefined}
            aria-describedby={fieldErrors.invite ? "login-invite-error" : "login-invite-hint"}
            oninput={() => (fieldErrors = { ...fieldErrors, invite: "" })}
          />
        </Field>
        {#if privacyUrl}
          <div class="pv-check">
            <input
              id="login-privacy"
              type="checkbox"
              class="pv-check__box"
              required
              checked={privacyAccepted}
              onchange={(e) => (acceptedUrl = e.currentTarget.checked ? privacyUrl : "")}
            />
            <div class="pv-check__label privacy">
              <label for="login-privacy">{t("login.privacyAccept")}</label>
              <button type="button" class="linklike" onclick={() => void window.palaver.openExternal(privacyUrl)}>
                {t("login.privacyPolicy")}
              </button>
            </div>
          </div>
        {/if}
      {/if}
      {#if mode === "login"}
        <button
          type="button"
          class="pv-btn pv-btn--ghost pv-screen__link"
          onclick={() => {
            setMode("recover");
          }}>{t("login.forgot")}</button
        >
        {#if offersQr}
          <button type="button" class="pv-btn pv-btn--ghost pv-screen__link" onclick={signInByQr}>{t("login.qr")}</button>
        {/if}
      {:else if mode === "recover"}
        <button
          type="button"
          class="pv-btn pv-btn--ghost pv-screen__link"
          onclick={() => {
            setMode("login");
          }}>{t("login.backToLogin")}</button
        >
      {/if}
    </div>

    {#snippet footer()}
      <button class="pv-btn pv-btn--primary" type="submit" disabled={busy}>
        {#if busy && mode !== "login"}
          {t("login.preparing")}
        {:else if mode === "login"}
          {t("login.signIn")}
        {:else if mode === "recover"}
          {t("login.recoverSubmit")}
        {:else}
          {t("login.createAccount")}
        {/if}
      </button>
      <LegalLinks rules={policy} />
    {/snippet}
  </Screen>
{/if}

</div>

{#if qr}
  <QrSignIn server={url} onSignedIn={onLoggedIn} onClose={() => (qr = false)} />
{/if}

{#if picking}
  <Modal
    title={t("login.serverChange")}
    onClose={() => {
      picking = false;
      qrAfterPick = false;
    }}
  >
    <Field id="server-address" label={t("login.serverAddress")}>
      <input
        id="server-address"
        class="pv-input"
        bind:value={candidate}
        placeholder={t("login.serverPlaceholder")}
        inputmode="url"
        autocomplete="url"
        autocapitalize="none"
        spellcheck="false"
        data-autofocus
        onkeydown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            void connect();
          }
        }}
      />
    </Field>
    {#if pickError}<Notice tone="warning">{pickError}</Notice>{/if}
    {#snippet actions()}
      <button
        type="button"
        class="pv-btn pv-btn--ghost"
        onclick={() => {
          picking = false;
          qrAfterPick = false;
        }}>{t("common.cancel")}</button
      >
      <button type="button" class="pv-btn pv-btn--primary" disabled={checking} onclick={() => void connect()}>
        {t("login.connect")}
      </button>
    {/snippet}
  </Modal>
{/if}

{#if dialog === "about"}<About onClose={() => (dialog = null)} />{/if}
<!-- Lazy-loaded. -->
{#if dialog === "settings"}
  {#await import("./Settings.svelte") then { default: Settings }}
    <Settings onClose={() => (dialog = null)} onAbout={() => (dialog = "about")} />
  {/await}
{/if}

<style>
  .signin {
    display: contents;
  }
  /* Smaller type for non-touch only (Android zooms inputs below 16px). */
  @media not (pointer: coarse) {
    .signin :global(.pv-field__label),
    .signin :global(.pv-seg__opt) {
      font-size: 12px;
      line-height: 16px;
    }
    .signin :global(.pv-input),
    .signin :global(.pv-row__label) {
      font-size: 13px;
      line-height: 18px;
    }
    .signin :global(.pv-field__hint),
    .signin :global(.pv-field__error),
    .signin :global(.pv-row__summary) {
      font-size: 11px;
      line-height: 14px;
    }
  }

  .privacy {
    align-items: flex-start;
  }
  .privacy .linklike {
    padding-left: 0;
  }

  .mono {
    font: 500 var(--pv-ts-mono-label) var(--pv-mono);
  }
</style>
