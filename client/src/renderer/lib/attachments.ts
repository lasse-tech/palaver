// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Message attachments (server/internal/attach): upload rules and cached object URLs.
// Not end-to-end encrypted (docs/e2ee.md).

import type { Api, AttachmentKind } from "./api";

/** Server limits (attach.MaxBytes, attach.MaxFiles). */
export const maxFileBytes = 25 * 1024 * 1024;
export const maxFiles = 10;

/** File types offered by the "+" menu. */
export type FileChoice = "image" | "video" | "text";

export const fileChoices = {
  image: {
    label: "file.image",
    hint: "file.imageHint",
    filter: "file.imageFilter",
    extensions: ["png", "jpg", "jpeg", "gif", "webp"],
    accept: "image/png,image/jpeg,image/gif,image/webp,.png,.jpg,.jpeg,.gif,.webp",
  },
  video: {
    label: "file.video",
    hint: "file.videoHint",
    filter: "file.videoFilter",
    extensions: ["mp4", "webm"],
    accept: "video/mp4,video/webm,.mp4,.webm",
  },
  text: {
    label: "file.text",
    hint: "file.textHint",
    filter: "file.textFilter",
    extensions: ["txt", "log", "md", "markdown", "csv", "json", "ini", "cfg", "conf", "yaml", "yml", "toml", "xml", "lua", "vtt"],
    accept:
      "text/plain,text/markdown,.txt,.log,.md,.markdown,.csv,.json,.ini,.cfg,.conf,.yaml,.yml,.toml,.xml,.lua,.vtt",
  },
} as const;

const mediaTypes: Record<string, AttachmentKind> = {
  "image/png": "image",
  "image/jpeg": "image",
  "image/gif": "image",
  "image/webp": "image",
  "video/mp4": "video",
  "video/webm": "video",
};

/** Likely attachment kind of a file. */
export function guessKind(file: File): AttachmentKind {
  const media = mediaTypes[file.type];
  if (media) return media;
  return /\.(md|markdown)$/i.test(file.name) ? "markdown" : "text";
}

/** Server limit for a video poster (attach.MaxPosterBytes). */
const maxPosterBytes = 64 * 1024;

/** Size of an image or video; poster for videos if drawn. */
export interface Measured {
  width: number;
  height: number;
  poster?: Blob;
}

/** Pixel size of an image or video; null if it does not load. */
export async function measure(file: File, kind: AttachmentKind): Promise<Measured | null> {
  if (kind === "image") {
    try {
      const bitmap = await createImageBitmap(file);
      const size = { width: bitmap.width, height: bitmap.height };
      bitmap.close();
      return size;
    } catch {
      return null;
    }
  }
  if (kind !== "video") return null;
  const url = URL.createObjectURL(file);
  const video = document.createElement("video");
  try {
    const loaded = await new Promise<boolean>((resolve) => {
      video.preload = "auto";
      video.muted = true;
      video.onloadedmetadata = () => {
        resolve(true);
      };
      video.onerror = () => {
        resolve(false);
      };
      video.src = url;
    });
    if (!loaded || video.videoWidth === 0) return null;
    const size = { width: video.videoWidth, height: video.videoHeight };
    const poster = await still(video);
    return poster ? { ...size, poster } : size;
  } finally {
    video.removeAttribute("src");
    video.load();
    URL.revokeObjectURL(url);
  }
}

/** JPEG poster of a loaded video within maxPosterBytes; null on timeout. */
async function still(video: HTMLVideoElement): Promise<Blob | null> {
  const at = Number.isFinite(video.duration) ? Math.min(1, video.duration / 10) : 0;
  const seeked = await new Promise<boolean>((resolve) => {
    const timer = setTimeout(() => {
      resolve(false);
    }, 5000);
    video.onseeked = () => {
      clearTimeout(timer);
      resolve(true);
    };
    video.currentTime = at;
  });
  if (!seeked) return null;
  for (const [side, quality] of [
    [640, 0.8],
    [640, 0.6],
    [480, 0.6],
    [320, 0.6],
  ] as const) {
    const scale = Math.min(1, side / Math.max(video.videoWidth, video.videoHeight));
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(video.videoWidth * scale);
    canvas.height = Math.round(video.videoHeight * scale);
    canvas.getContext("2d")?.drawImage(video, 0, 0, canvas.width, canvas.height);
    const blob = await new Promise<Blob | null>((resolve) => {
      canvas.toBlob(resolve, "image/jpeg", quality);
    });
    if (blob && blob.size <= maxPosterBytes) return blob;
  }
  return null;
}

/** Video posters by channel/id, as object URLs; never evicted. */
const posters = new Map<string, Promise<string>>();

/** The still picture of a video (Attachment.poster) as an object URL. */
export function posterUrl(api: Api, channel: number, id: number): Promise<string> {
  const key = `${api.server}/${String(channel)}/${String(id)}`;
  let job = posters.get(key);
  if (!job) {
    job = api.attachmentPoster(channel, id).then((blob) => URL.createObjectURL(blob));
    job.catch(() => {
      posters.delete(key);
    });
    posters.set(key, job);
  }
  return job;
}

/** A size in bytes for people: "830 KB", "4,2 MB". */
export function formatSize(bytes: number, locale: string): string {
  const units = ["B", "KB", "MB"] as const;
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  const digits = unit === 0 || value >= 10 ? 0 : 1;
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: digits }).format(value)} ${units[unit] ?? "B"}`;
}

/** File cache limit, in bytes. */
const cacheBytes = 200 * 1024 * 1024;

interface Cached {
  url: string;
  blob: Blob;
}

/** Fetched files by channel/id, as object URLs; LRU up to cacheBytes. */
class FileCache {
  private files = new Map<string, Promise<Cached>>();
  private sizes = new Map<string, number>();

  get(api: Api, channel: number, id: number): Promise<Cached> {
    const key = `${api.server}/${String(channel)}/${String(id)}`;
    const hit = this.files.get(key);
    if (hit) {
      // Moves to the end (LRU).
      this.files.delete(key);
      this.files.set(key, hit);
      return hit;
    }
    const job = api.attachment(channel, id).then((blob) => {
      this.sizes.set(key, blob.size);
      this.trim();
      return { url: URL.createObjectURL(blob), blob };
    });
    job.catch(() => {
      this.files.delete(key);
    });
    this.files.set(key, job);
    return job;
  }

  /** Signed out: drops a server's files. */
  forget(server: string): void {
    for (const [key, job] of this.files) {
      if (!key.startsWith(`${server}/`)) continue;
      this.files.delete(key);
      this.sizes.delete(key);
      void job.then(
        (c) => {
          URL.revokeObjectURL(c.url);
        },
        () => undefined,
      );
    }
  }

  private trim(): void {
    let total = 0;
    for (const size of this.sizes.values()) total += size;
    for (const [key, job] of this.files) {
      if (total <= cacheBytes) break;
      const size = this.sizes.get(key);
      if (size === undefined) continue;
      total -= size;
      this.files.delete(key);
      this.sizes.delete(key);
      // Revokes the URL.
      void job.then((c) => {
        URL.revokeObjectURL(c.url);
      });
    }
  }
}

export const files = new FileCache();

/** Saves an attached file where the user chooses. */
export async function save(api: Api, channel: number, id: number, name: string): Promise<boolean> {
  const { blob } = await files.get(api, channel, id);
  return window.palaver.saveFile(name, new Uint8Array(await blob.arrayBuffer()));
}
