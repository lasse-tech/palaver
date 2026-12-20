// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import { untrack } from "svelte";

import type { StageView } from "../../shared/bridge";
import { ApiError, type Channel, type MinutesInfo } from "./api";
import { i18n, t } from "./i18n.svelte";
import type { MainContext } from "./main-context";
import type { MenuItem } from "./menu";
import { templateText, withLineBreaks } from "./minutes";
import type { MinutesExport } from "./minutes-export";
import { MinutesEditorControl } from "./minutes-control.svelte";
import { downloadMinutes, postMinutes, templateFor } from "./minutes-export";
import { MinutesSync } from "./minutes-sync.svelte";
import { type ChannelTemplate, fillTemplate, loadTemplates } from "./minutes-templates";

/** The joined voice channel's minutes (#120): sync, template menu, end dialog, notes. */
export class MinutesSession {
  /** The synced minutes; may still belong to a channel just left. */
  sync = $state<MinutesSync | null>(null);
  /** The template menu, where it opened. */
  menu = $state<{ x: number; y: number } | null>(null);
  /** The end confirmation is open. */
  endAsk = $state(false);
  /** A short notice for the banner. */
  note = $state("");
  /** The stage while minutes run: video only until someone opens the minutes (phones: anything but video shows them). */
  view = $state<StageView>("video");
  /** The joined channel's own templates, loaded with the menu. */
  templates = $state<ChannelTemplate[]>([]);
  /** Between the editor and its toolbar. */
  readonly control = new MinutesEditorControl();

  readonly #ctx: MainContext;
  readonly #voiceChat: () => Channel | null;
  readonly #voiceId: () => number | undefined;
  /** Newest load wins. */
  #loads = 0;
  #channel: number | null = null;

  /** voiceChat: the joined voice channel from the channel list; voiceId: the call's channel id. */
  constructor(ctx: MainContext, voiceChat: () => Channel | null, voiceId: () => number | undefined) {
    this.#ctx = ctx;
    this.#voiceChat = voiceChat;
    this.#voiceId = voiceId;
    $effect(() => {
      const id = this.#voiceChat()?.id ?? null;
      if (id === this.#channel) return;
      this.#channel = id;
      untrack(() => void this.load());
    });
  }

  /** The joined voice channel's running minutes, or null. */
  readonly current = $derived.by(() => (this.sync !== null && this.sync.channel === this.#voiceId() ? this.sync : null));

  /** The template menu: the channel's own templates, then the built-in ones. */
  readonly templateItems = $derived<MenuItem[]>([
    ...this.templates.map((tpl) => ({
      label: tpl.name,
      onSelect: () => {
        this.start((now) => fillTemplate(tpl.text, now, i18n.locale));
      },
    })),
    ...(this.templates.length > 0 ? ["separator" as const] : []),
    {
      label: t("minutes.templateBoard"),
      onSelect: () => {
        this.start((now) => templateText("board", now, i18n.locale));
      },
    },
    {
      label: t("minutes.templateBlank"),
      onSelect: () => {
        this.start(() => "");
      },
    },
  ]);

  /** Opens the template menu below anchor's right edge, after loading the channel's templates. */
  openMenu(anchor: HTMLElement | undefined): void {
    const r = anchor?.getBoundingClientRect();
    const c = this.#voiceChat();
    if (!r || !c) return;
    const at = { x: r.right, y: r.bottom + 4 };
    void loadTemplates(this.#ctx.api, c)
      .catch((err: unknown) => {
        console.warn("minutes templates", err);
        return [];
      })
      .then((list) => {
        this.templates = list;
        this.menu = at;
      });
  }

  #notify(text: string): void {
    this.note = text;
    setTimeout(() => {
      if (this.note === text) this.note = "";
    }, 4000);
  }

  /** Stops syncing the minutes shown. */
  drop(): void {
    this.sync?.close();
    this.sync = null;
    this.view = "video";
    this.endAsk = false;
  }

  #open(c: Channel, info: MinutesInfo): MinutesSync {
    this.drop();
    const ctx = this.#ctx;
    const sync: MinutesSync = new MinutesSync({
      api: ctx.api,
      events: ctx.events,
      channel: c,
      info,
      me: { id: ctx.me.user.id, name: ctx.me.user.display_name },
      canWrite: ctx.canIn(c, "speak"),
      nameOf: (userId) => ctx.members.find((m) => m.id === userId)?.display_name ?? t("minutes.someone"),
      onGone: () => {
        if (this.sync === sync) void this.load();
      },
    });
    sync.start();
    this.sync = sync;
    return sync;
  }

  /** Shows the joined voice channel's running minutes, or none. */
  async load(): Promise<void> {
    const c = untrack(() => this.#voiceChat());
    const load = ++this.#loads;
    if (c === null || c.landing || this.#ctx.me.user.pending) {
      this.drop();
      return;
    }
    let info: MinutesInfo | null;
    try {
      info = await this.#ctx.api.minutes(c.id);
    } catch (err) {
      console.warn("minutes", err);
      return;
    }
    if (load !== this.#loads) return;
    if (info === null) {
      if (this.sync?.channel === c.id) this.#notify(t("minutes.endedBy"));
      this.drop();
      return;
    }
    if (this.sync?.info.id !== info.id || this.sync.channel !== c.id) this.#open(c, info);
  }

  /** Starts minutes with the template's text for the start time; shows running ones if someone was quicker. */
  start(template: (now: Date) => string): void {
    const c = this.#voiceChat();
    if (!c) return;
    void this.#ctx.run(async () => {
      let info: MinutesInfo;
      try {
        info = await this.#ctx.api.startMinutes(c.id);
      } catch (err) {
        if (!(err instanceof ApiError && err.code === "minutes_running")) throw err;
        await this.load();
        return;
      }
      const text = templateFor(info, template);
      if (text) this.#open(c, info).text.insert(0, text);
      else this.#open(c, info);
      this.view = "split";
    });
  }

  /** Whoever started the minutes, or a moderator, may end them. */
  mayEnd(m: MinutesSync): boolean {
    const c = this.#voiceChat();
    return m.info.started_by?.id === this.#ctx.me.user.id || (c !== null && this.#ctx.canIn(c, "moderate"));
  }

  /** May post the minutes as a file into the voice channel's chat. */
  canPost(): boolean {
    const c = this.#voiceChat();
    return c !== null && this.#ctx.canIn(c, "send_messages") && this.#ctx.canIn(c, "attach_files");
  }

  /** Posts the minutes into the voice channel's chat as a Markdown file. */
  async #post(m: MinutesSync): Promise<void> {
    const c = this.#voiceChat();
    if (!c) return;
    await postMinutes(this.#ctx.api, c, this.#ctx.me.user.id, m);
  }

  /** Ends the minutes for everyone; posts them first if allowed. */
  end(): void {
    const m = this.current;
    this.endAsk = false;
    if (!m) return;
    void this.#ctx.run(async () => {
      if (this.canPost()) await this.#post(m);
      else await m.flushNow();
      await this.#ctx.api.endMinutes(m.channel, m.info.id);
      if (this.sync === m) this.drop();
    });
  }

  exportAs(kind: MinutesExport): void {
    const m = this.current;
    if (!m) return;
    const run = this.#ctx.run;
    if (kind === "post") {
      void run(async () => {
        await this.#post(m);
        this.#notify(t("minutes.posted"));
      });
      return;
    }
    if (kind === "download") {
      void run(() => downloadMinutes(m));
      return;
    }
    if (kind === "wiki") {
      void run(async () => {
        const { toWiki } = await import("./minutes-wiki");
        await navigator.clipboard.writeText(toWiki(m.text.toJSON()));
        this.#notify(t("minutes.copiedWiki"));
      });
      return;
    }
    void run(async () => {
      await navigator.clipboard.writeText(withLineBreaks(m.text.toJSON()));
      this.#notify(t("minutes.copied"));
    });
  }
}
