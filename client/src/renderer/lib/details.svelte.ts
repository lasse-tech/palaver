// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { CertificateInfo } from "../../shared/bridge";
import { type Api, type Me, type ServerInfo, isAdminStats } from "./api";
import { dateTime, duration, platformName, signedSeconds } from "./format";
import { i18n, t } from "./i18n.svelte";
import { errorText } from "./messages";
import { settings } from "./settings.svelte";
import type { Voice, VoiceDiagnostics } from "./voice.svelte";

// Facts for the settings ("Serverdetails"): server, connection, device; without a server only the device.

/** The areas the facts are shown in. */
export type FactArea = "server" | "connection" | "device";

/** advanced: shown to admins only, after "Erweitert". */
export interface FactRow {
  label: string;
  value: string;
  advanced?: boolean;
}

export interface FactSection {
  area: FactArea;
  title: string;
  rows: FactRow[];
  advanced?: boolean;
}

/** The server side: absent on the sign-in screen. */
export interface DetailsServer {
  api: Api;
  voice: Voice;
  /** As the app shows it (administration mode: the member's view). */
  me: () => Me;
}

const hostOf = (url: string): string => {
  try {
    return new URL(url).hostname;
  } catch {
    return "";
  }
};

export class Details {
  info = $state<ServerInfo | null>(null);
  latencyMs = $state<number | null>(null);
  clockOffsetMs = $state<number | null>(null);
  apiCert = $state<CertificateInfo | null>(null);
  livekitCert = $state<CertificateInfo | null>(null);
  diag = $state<VoiceDiagnostics | null>(null);
  error = $state("");
  /** Facts of the first view loaded. */
  loaded = $state(false);
  /** Admins asked for the advanced facts. */
  advanced = $state(false);

  readonly server: DetailsServer | null;

  constructor(server: DetailsServer | null) {
    this.server = server;
  }

  get isAdmin(): boolean {
    return this.server?.me().permissions.includes("admin") ?? false;
  }

  /** The address without its scheme, as the sidebar shows it. */
  get host(): string {
    return this.server?.api.server.replace(/^https?:\/\//, "") ?? "";
  }

  /** Loads, then keeps the voice facts fresh; returns the stop. */
  start(): () => void {
    const server = this.server;
    if (!server) {
      this.loaded = true;
      return () => undefined;
    }
    const refresh = async (): Promise<void> => {
      this.diag = await server.voice.diagnostics();
    };
    void Promise.allSettled([this.load(server.api), refresh()]).then(() => (this.loaded = true));
    const timer = setInterval(() => void refresh(), 2000);
    return () => {
      clearInterval(timer);
    };
  }

  private async load(api: Api): Promise<void> {
    this.error = "";
    try {
      const sentAt = Date.now();
      const started = performance.now();
      const data = await api.serverInfo();
      const took = performance.now() - started;
      this.info = data;
      this.latencyMs = Math.round(took);
      // Server clock read at half the round trip.
      this.clockOffsetMs = sentAt + took / 2 - Date.parse(data.server_time);
      this.apiCert = await window.palaver.certificate(hostOf(api.server));
      this.livekitCert = data.livekit_url ? await window.palaver.certificate(hostOf(data.livekit_url)) : null;
    } catch (err) {
      this.error = errorText(err);
    }
  }

  readonly sections = $derived.by((): FactSection[] => {
    const none = t("server.none");
    const orNone = (v: string | number | null | undefined): string =>
      v === null || v === undefined || v === "" ? none : String(v);
    const out: FactSection[] = [];
    const server = this.server;
    const s = this.info;
    if (server && s) {
      const api = server.api;
      const stats = s.stats;
      const livekit = s.livekit_url;
      out.push({
        area: "server",
        title: t("server.secServer"),
        rows: [
          { label: t("server.name"), value: s.name },
          { label: t("server.address"), value: api.server },
          ...(s.version !== undefined
            ? [
                { label: t("server.version"), value: s.version },
                { label: "Go", value: orNone(s.go_version) },
                { label: t("server.platform"), value: `${platformName(s.os ?? "")} (${s.arch ?? ""})` },
              ]
            : []),
          ...(s.started_at !== undefined
            ? [
                { label: t("server.startedAt"), value: dateTime(s.started_at), advanced: true },
                {
                  label: t("server.uptime"),
                  value: duration(Date.parse(s.server_time) - Date.parse(s.started_at)),
                  advanced: true,
                },
              ]
            : []),
          { label: t("server.serverTime"), value: dateTime(s.server_time) },
          {
            label: t("server.clockOffset"),
            value: this.clockOffsetMs === null ? none : signedSeconds(this.clockOffsetMs),
            advanced: true,
          },
        ],
      });
      if (isAdminStats(stats)) {
        out.push(
          {
            area: "server",
            title: t("server.secDatabase"),
            advanced: true,
            rows: [
              { label: "PostgreSQL", value: stats.database_version },
              {
                label: t("server.schema"),
                value: stats.migrated_at
                  ? t("server.schemaValue", { name: stats.last_migration, at: dateTime(stats.migrated_at) })
                  : orNone(stats.last_migration),
              },
            ],
          },
          {
            area: "server",
            title: t("server.secContents"),
            advanced: true,
            rows: [
              { label: t("server.accounts"), value: String(stats.users) },
              { label: t("server.textChannels"), value: String(stats.text_channels) },
              { label: t("server.voiceChannels"), value: String(stats.voice_channels) },
              { label: t("server.sessions"), value: String(stats.active_sessions) },
              { label: t("server.pendingUsers"), value: String(stats.pending_users) },
            ],
          },
        );
      }
      out.push(
        {
          area: "server",
          title: t("server.secLimits"),
          advanced: true,
          rows: [
            {
              label: t("server.registration"),
              value: s.open_registration ? t("server.registrationOpen") : t("server.registrationInvite"),
            },
            {
              label: t("server.limitUsername"),
              value: t("server.rangeChars", { min: s.limits.username_min, max: s.limits.username_max }),
            },
            { label: t("server.limitDisplayName"), value: t("server.maxChars", { max: s.limits.display_name_max }) },
            {
              label: t("server.limitPassword"),
              value: t("server.rangeChars", { min: s.limits.password_min, max: s.limits.password_max }),
            },
            { label: t("server.limitChannelName"), value: t("server.maxChars", { max: s.limits.channel_name_max }) },
            {
              label: t("server.limitInvites"),
              value: t("server.inviteRule", { uses: s.limits.invite_max_uses, hours: s.limits.invite_max_hours }),
            },
            { label: t("server.limitSession"), value: t("server.days", { n: s.limits.session_days }) },
            {
              label: t("server.limitPictures"),
              value: t("server.pictureRule", {
                min: s.limits.picture_min_side,
                max: s.limits.picture_max_side,
                mb: Math.round(s.limits.picture_max_bytes / (1024 * 1024)),
                side: s.limits.picture_stored_side,
              }),
            },
            {
              label: t("server.limitIcon"),
              value: t("server.iconRule", {
                min: s.limits.picture_min_side,
                max: s.limits.picture_max_side,
                mb: Math.round(s.limits.picture_max_bytes / (1024 * 1024)),
                icon: s.limits.icon_max_side,
              }),
            },
          ],
        },
        {
          area: "connection",
          title: t("server.secConnection"),
          rows: [
            { label: t("server.apiLatency"), value: this.latencyMs === null ? none : t("unit.ms", { n: this.latencyMs }) },
            ...certRows(this.apiCert, api.server, t("server.tlsSubject")),
            ...(livekit !== undefined
              ? [
                  { label: t("server.livekit"), value: livekit },
                  ...certRows(this.livekitCert, livekit, t("server.livekitTls")),
                ]
              : []),
          ],
        },
      );
    }

    if (server) {
      const d = this.diag;
      const media = d?.media;
      out.push({
        area: "connection",
        title: t("server.secVoice"),
        rows: !d
          ? [{ label: t("server.voiceState"), value: none }]
          : [
              { label: t("server.voiceChannel"), value: d.channel },
              { label: t("server.livekit"), value: d.url },
              { label: t("server.voiceState"), value: d.state },
              { label: t("server.lkVersion"), value: orNone(d.serverVersion) },
              { label: t("server.lkRegion"), value: orNone(d.serverRegion) },
              { label: t("server.lkNode"), value: orNone(d.serverNode) },
              { label: t("server.lkProtocol"), value: orNone(d.protocolVersion) },
              { label: t("server.participants"), value: String(d.participants) },
              ...(media
                ? [
                    {
                      label: t("server.mediaPath"),
                      value: t("server.mediaPathValue", {
                        protocol: media.protocol.toUpperCase() || none,
                        local: orNone(media.localType),
                        remote: orNone(media.remoteType),
                      }),
                    },
                    {
                      label: t("server.mediaRemote"),
                      value: media.remoteAddress
                        ? `${media.remoteAddress}${media.remotePort === null ? "" : `:${String(media.remotePort)}`}`
                        : none,
                    },
                    { label: t("server.mediaRtt"), value: media.rttMs === null ? none : t("unit.ms", { n: media.rttMs }) },
                    {
                      label: t("server.mediaBitrate"),
                      value: media.outgoingKbps === null ? none : t("unit.kbps", { n: media.outgoingKbps }),
                    },
                  ]
                : [{ label: t("server.mediaPath"), value: none }]),
            ],
      });
    }

    const v = window.palaver.versions;
    const themeName = {
      system: t("settings.themeSystem"),
      light: t("settings.light"),
      dark: t("settings.dark"),
      office: t("settings.office"),
      neon: t("settings.neon"),
    };
    out.push({
      area: "device",
      title: t("server.secClient"),
      rows: [
        { label: t("server.appVersion"), value: v.app },
        // Web: browser and OS; Android: WebView; else Electron versions.
        ...(window.palaver.platform === "web"
          ? [
              { label: t("server.browser"), value: v.chrome },
              {
                label: t("server.os"),
                value: window.palaver.osLabel
                  ? `${window.palaver.osLabel} ${window.palaver.osVersion} (${window.palaver.arch})`
                  : window.palaver.os
                    ? platformName(window.palaver.os)
                    : none,
              },
            ]
          : [
              ...(window.palaver.platform === "android"
                ? [{ label: "Android System WebView", value: v.chrome }]
                : [
                    { label: "Electron", value: v.electron },
                    { label: "Chromium", value: v.chrome },
                    { label: "Node.js", value: v.node },
                    { label: "V8", value: v.v8 },
                  ]),
              {
                label: t("server.os"),
                value: `${platformName(window.palaver.platform)} ${window.palaver.osVersion} (${window.palaver.arch})`,
              },
            ]),
        {
          label: t("server.language"),
          value: i18n.locale,
        },
        {
          label: t("server.theme"),
          value: themeName[settings.resolvedTheme],
        },
      ],
    });
    if (server) {
      const me = server.me();
      out.push({
        area: "device",
        title: t("server.secAccount"),
        rows: [
          { label: t("server.userId"), value: String(me.user.id) },
          { label: t("server.username"), value: me.user.username },
          { label: t("server.permissions"), value: me.permissions.join(", ") || none },
        ],
      });
    }
    return out;
  });

  /** What is on screen: the advanced rows only for admins who asked for them. */
  readonly visible = $derived.by((): FactSection[] => {
    const show = this.isAdmin && this.advanced;
    return this.sections
      .filter((sec) => show || !sec.advanced)
      .map((sec) => ({ ...sec, rows: sec.rows.filter((r) => show || !r.advanced) }))
      .filter((sec) => sec.rows.length > 0);
  });

  /** Exactly what is visible, over all three areas, as text. */
  text(): string {
    return this.visible.map((s) => [s.title, ...s.rows.map((r) => `  ${r.label}: ${r.value}`)].join("\n")).join("\n\n");
  }
}

function certRows(cert: CertificateInfo | null, url: string, subjectLabel: string): FactRow[] {
  if (!url.startsWith("https:") && !url.startsWith("wss:")) return [{ label: subjectLabel, value: t("server.noTls") }];
  // No certificate on Android (#18) and in the browser.
  if (!cert) return [{ label: subjectLabel, value: t("server.none") }];
  return [
    { label: subjectLabel, value: cert.subject },
    { label: t("server.tlsIssuer"), value: cert.issuer },
    {
      label: t("server.tlsValid"),
      value: t("server.tlsValidValue", {
        from: dateTime(cert.validFrom * 1000),
        until: dateTime(cert.validUntil * 1000),
      }),
    },
    { label: t("server.tlsFingerprint"), value: cert.fingerprint },
  ];
}
