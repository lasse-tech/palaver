// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// A text channel's draft: text, files being uploaded, the first link's preview.
// Construct during component initialisation (owns effects).

import { untrack } from "svelte";
import { SvelteSet } from "svelte/reactivity";

import { type Api, ApiError, type Attachment, type AttachmentKind } from "./api";
import { guessKind, maxFileBytes, maxFiles, measure } from "./attachments";
import { t } from "./i18n.svelte";
import { errorText } from "./messages";
import * as previews from "./preview";
import { settings } from "./settings.svelte";

/** A file in the composer: uploading, uploaded, or failed. */
export interface Pending {
  key: number;
  name: string;
  size: number;
  kind: AttachmentKind;
  progress: number;
  uploaded: Attachment | null;
  error: string;
  /** Video without a picture this client can show. */
  noPicture: boolean;
  abort: AbortController;
}

/** The draft's link preview: being built, built, or none. */
export interface DraftPreview {
  url: string;
  preview: previews.LinkPreview | null;
  loading: boolean;
}

export class Draft {
  text = $state("");
  /** Files, in the order they were added. */
  files = $state<Pending[]>([]);
  preview = $state<DraftPreview | null>(null);
  readonly uploading = $derived(this.files.some((p) => p.uploaded === null && p.error === ""));

  /** Links whose preview the user removed from this draft. */
  readonly #dismissed = new SvelteSet<string>();
  #job: Promise<previews.LinkPreview | null> | null = null;
  #key = 0;

  constructor() {
    // preview build, 500 ms after the first link appears
    $effect(() => {
      const url = previews.firstLink(this.text);
      if (!settings.current.linkPreviews || !previews.canBuild() || !url || this.#dismissed.has(url)) {
        this.preview = null;
        return;
      }
      if (untrack(() => this.preview?.url) === url) return;
      const timer = setTimeout(() => {
        void this.#start(url);
      }, 500);
      return () => {
        clearTimeout(timer);
      };
    });

    // destroy: cancel running uploads
    $effect(() => () => {
      for (const p of untrack(() => this.files)) p.abort.abort();
    });
  }

  #start(url: string): Promise<previews.LinkPreview | null> {
    this.preview = { url, preview: null, loading: true };
    const job = previews.build(url).catch(() => null);
    this.#job = job;
    void job.then((p) => {
      if (this.preview?.url === url) this.preview = { url, preview: p, loading: false };
    });
    return job;
  }

  /** The preview to send with a text: ready, or waited for up to 4 s. */
  async previewFor(text: string): Promise<previews.LinkPreview | null> {
    const url = previews.firstLink(text);
    if (!url || this.#dismissed.has(url) || !settings.current.linkPreviews || !previews.canBuild()) return null;
    const d = this.preview;
    let job: Promise<previews.LinkPreview | null> | null;
    if (d?.url !== url) job = this.#start(url);
    else job = d.loading ? this.#job : Promise.resolve(d.preview);
    if (!job) return null;
    const timeout = new Promise<null>((resolve) => {
      setTimeout(() => {
        resolve(null);
      }, 4000);
    });
    return Promise.race([job, timeout]);
  }

  removePreview(): void {
    if (this.preview) this.#dismissed.add(this.preview.url);
    this.preview = null;
  }

  /** After sending: everything empty. */
  clear(): void {
    this.text = "";
    this.files = [];
    this.preview = null;
    this.#dismissed.clear();
  }

  /** Adds files and starts their uploads; returns the error to show ("" for none). */
  addFiles(api: Api, channelId: number, list: Iterable<File>): string {
    let error = "";
    for (const file of list) {
      if (this.files.length >= maxFiles) return t("file.tooMany", { max: maxFiles });
      if (file.size > maxFileBytes) {
        error = t("error.attachment_too_large", { fileMb: maxFileBytes / 1024 / 1024 });
        continue;
      }
      if (file.size === 0) {
        error = t("error.unsupported_attachment");
        continue;
      }
      const p: Pending = {
        key: ++this.#key,
        name: file.name || t("file.pasted"),
        size: file.size,
        kind: guessKind(file),
        progress: 0,
        uploaded: null,
        error: "",
        noPicture: false,
        abort: new AbortController(),
      };
      this.files.push(p);
      void this.#upload(api, channelId, file, p.key);
    }
    return error;
  }

  async #upload(api: Api, channelId: number, file: File, key: number): Promise<void> {
    const find = (): Pending | undefined => this.files.find((p) => p.key === key);
    const first = find();
    if (!first) return;
    try {
      const size = await measure(file, first.kind);
      if (first.kind === "video" && !size) first.noPicture = true;
      const uploaded = await api.uploadAttachment(
        channelId,
        file,
        first.name,
        size && { width: size.width, height: size.height },
        (fraction) => {
          const p = find();
          if (p) p.progress = fraction;
        },
        first.abort.signal,
      );
      // no poster: video shows a play button only
      if (size?.poster) await api.setAttachmentPoster(channelId, uploaded.id, size.poster).catch(() => undefined);
      const p = find();
      if (p) {
        p.uploaded = uploaded;
        p.kind = uploaded.kind;
        p.progress = 1;
      }
    } catch (err) {
      if (err instanceof ApiError && err.code === "aborted") return;
      const p = find();
      if (p) p.error = errorText(err);
    }
  }

  /** Removes a file, aborting its upload; true if no failed file is left. */
  removeFile(key: number): boolean {
    this.files.find((p) => p.key === key)?.abort.abort();
    this.files = this.files.filter((p) => p.key !== key);
    return this.files.every((p) => p.error === "");
  }
}
