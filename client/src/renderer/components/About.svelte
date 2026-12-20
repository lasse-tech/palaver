<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import Modal from "./Modal.svelte";
  import Logo from "./ui/Logo.svelte";

  interface Props {
    onClose: () => void;
  }

  let { onClose }: Props = $props();

  const v = window.palaver.versions;
  const android = window.palaver.platform === "android";
  const web = window.palaver.platform === "web";

  // Platform-specific credits: web (scrypt.worker.ts), Android (android/app/build.gradle.kts), Electron.
  const platformCredits = $derived(
    web
      ? [{ name: t("about.nobleHashes"), license: "MIT", url: "https://paulmillr.com/noble/" }]
      : android
      ? [
          {
            name: "Android System WebView / Chromium",
            license: t("about.chromiumLicenses"),
            url: "https://www.chromium.org",
          },
          { name: "AndroidX (Activity, Core, WebKit)", license: "Apache-2.0", url: "https://developer.android.com/jetpack/androidx" },
          { name: "Kotlin", license: "Apache-2.0", url: "https://kotlinlang.org" },
          { name: "Bouncy Castle", license: "MIT", url: "https://www.bouncycastle.org" },
        ]
      : [
          { name: "Electron / Chromium", license: t("about.chromiumLicenses"), url: "https://www.electronjs.org" },
          { name: t("about.uiohook"), license: "MIT", url: "https://github.com/SnosMe/uiohook-napi" },
          ...(window.palaver.appAudio
            ? [{ name: t("about.venmic"), license: "MPL-2.0", url: "https://github.com/Vencord/venmic" }]
            : []),
        ],
  );

  // Third-party software and fonts; OFL texts under licenses/.
  const credits = $derived([
    ...platformCredits,
    { name: t("about.livekit"), license: "Apache-2.0", url: "https://livekit.io" },
    { name: "Svelte", license: "MIT", url: "https://svelte.dev" },
    { name: "marked", license: "MIT", url: "https://marked.js.org" },
    { name: "CodeMirror", license: "MIT", url: "https://codemirror.net" },
    { name: "Yjs", license: "MIT", url: "https://yjs.dev" },
    { name: t("about.emojibase"), license: "MIT", url: "https://emojibase.dev" },
    { name: t("about.opus"), license: "BSD-3-Clause", url: "https://opus-codec.org" },
    { name: "WebRTC", license: "BSD-3-Clause", url: "https://webrtc.org" },
    { name: "pgx (Server)", license: "MIT", url: "https://github.com/jackc/pgx" },
    { name: "Inter", license: "OFL-1.1", url: "https://rsms.me/inter/" },
    { name: "JetBrains Mono", license: "OFL-1.1", url: "https://github.com/JetBrains/JetBrainsMono" },
    { name: "Noto Sans, Noto Sans Mono", license: "OFL-1.1", url: "https://notofonts.github.io" },
  ]);

  function open(url: string): void {
    void window.palaver.openExternal(url);
  }
</script>

<Modal title={t("common.about")} {onClose}>
  <div class="head">
    <Logo size={48} />
    <!-- One sentence per line. -->
    <p class="lead">{t("about.lead")}<br />{t("about.lead2")}</p>
  </div>
  <dl>
    <dt>{t("about.version")}</dt>
    <dd>
      {v.app}
      <span class="hint"
        >({web ? v.chrome : android ? `WebView ${v.chrome}` : `Electron ${v.electron}, Chromium ${v.chrome}`})</span
      >
    </dd>
    <dt>{t("about.copyright")}</dt>
    <dd>© 2026 lasse tech, Lars Gossard</dd>
    <dt>{t("about.license")}</dt>
    <dd>{t("about.licenseName")}</dd>
    <dt>{t("about.contact")}</dt>
    <dd>
      <button type="button" class="linklike" onclick={() => { open("mailto:lars@lasse-tech.de"); }}>lars@lasse-tech.de</button>
    </dd>
    <dt>{t("about.privacy")}</dt>
    <dd>
      <button type="button" class="linklike" onclick={() => { open(t("about.privacyUrl")); }}>{t("about.privacyLink")}</button>
    </dd>
  </dl>
  <h3 class="overline">{t("about.credits")}</h3>
  <ul>
    {#each credits as c (c.url)}
      <li>
        <button type="button" class="linklike" onclick={() => { open(c.url); }}>{c.name}</button>
        <span class="hint">{c.license}</span>
      </li>
    {/each}
  </ul>
  {#snippet actions()}
    <!-- Chip text not translated. -->
    <span class="chip" role="img" aria-label={t("about.madeWith")}>
      <span aria-hidden="true">Made with</span>
      <svg class="heart" viewBox="0 0 24 24" aria-hidden="true">
        <path
          d="M12 21.35l-1.45-1.32C5.4 15.36 2 12.28 2 8.5 2 5.42 4.42 3 7.5 3c1.74 0 3.41.81 4.5 2.09C13.09 3.81 14.76 3 16.5 3 19.58 3 22 5.42 22 8.5c0 3.78-3.4 6.86-8.55 11.54L12 21.35z"
        />
      </svg>
      <span aria-hidden="true">in Europe</span>
    </span>
    <button type="button" class="pv-btn pv-btn--primary" data-autofocus onclick={onClose}>{t("common.close")}</button>
  {/snippet}
</Modal>

<style>
  .head {
    display: flex;
    gap: var(--space-4);
    align-items: center;
  }

  .lead {
    margin: 0;
    color: var(--fg-muted);
  }

  dl {
    margin: 0;
    display: grid;
    grid-template-columns: max-content 1fr;
    align-items: center;
    gap: var(--space-2) var(--space-4);
    font-size: 13px;
    line-height: 18px;
  }

  dt {
    color: var(--fg-muted);
  }

  dd {
    margin: 0;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: var(--space-1) var(--space-4);
  }

  li {
    display: contents;
  }

  li .hint {
    align-self: center;
  }

  /* Inline link button, no padding. */
  .linklike {
    justify-self: start;
    padding: 0;
  }

  /* Phone width: name and licence stacked (#18). */
  @media (max-width: 520px) {
    ul {
      grid-template-columns: 1fr;
      gap: 0;
    }

    li .hint {
      align-self: start;
      margin-bottom: var(--space-2);
    }
  }

  .chip {
    margin-right: auto;
    align-self: center;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-pill);
    padding: 5px 12px;
    font: 500 var(--pv-ts-label) var(--pv-sans);
    color: var(--fg-muted);
  }

  /* Beating heart. */
  .heart {
    width: 16px;
    height: 16px;
    fill: var(--live);
    animation: beat 1.2s ease-in-out infinite;
  }

  @keyframes beat {
    0%,
    100% {
      transform: scale(1);
    }

    50% {
      transform: scale(1.14);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .heart {
      animation: none;
    }
  }
</style>
