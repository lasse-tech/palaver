// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Avatar upload limits (server/internal/avatar) and blob URL cache.

import { SvelteMap } from "svelte/reactivity";

import type { Api } from "./api";
import type { Key } from "./i18n.svelte";

const maxMegabytes = 5;

export const avatarLimits = {
  types: ["image/png", "image/jpeg"],
  maxBytes: maxMegabytes * 1024 * 1024,
  /** Profile pictures: both sides; server icon: the longer side. */
  minSide: 128,
  maxSide: 4096,
  /** Server icons are scaled down to this longer side. */
  iconMaxSide: 512,
} as const;

/** Limits as text parameters ({mb}, {min}, {max}, {icon}). */
export const avatarTextParams = {
  mb: maxMegabytes,
  min: avatarLimits.minSide,
  max: avatarLimits.maxSide,
  icon: avatarLimits.iconMaxSide,
};

/** Checks a profile picture before uploading; returns the error text key or null. */
export function checkAvatar(file: File): Promise<Key | null> {
  return check(file, (w, h) => w < avatarLimits.minSide || h < avatarLimits.minSide, "error.image_too_small");
}

/** Checks a server icon before uploading; returns the error text key or null. */
export function checkServerIcon(file: File): Promise<Key | null> {
  return check(file, (w, h) => Math.max(w, h) < avatarLimits.minSide, "error.icon_too_small");
}

async function check(file: File, small: (w: number, h: number) => boolean, tooSmall: Key): Promise<Key | null> {
  if (!(avatarLimits.types as readonly string[]).includes(file.type)) return "error.invalid_image";
  if (file.size > avatarLimits.maxBytes) return "error.image_too_large";
  let bitmap: ImageBitmap;
  try {
    bitmap = await createImageBitmap(file);
  } catch {
    return "error.invalid_image";
  }
  const { width, height } = bitmap;
  bitmap.close();
  if (small(width, height)) return tooSmall;
  if (width > avatarLimits.maxSide || height > avatarLimits.maxSide) return "error.image_dimensions_too_large";
  return null;
}

/** Fetched pictures by server, owner and version. */
class PictureCache {
  private readonly urls = new SvelteMap<string, string>();
  private readonly latest = new Map<string, { version: number; url: string }>();
  private readonly pending = new Set<string>();

  /** A user's profile picture URL once loaded; loads on first request. */
  url(api: Api, userId: number, version: number | null): string | undefined {
    return this.get(`${api.server}/user-${String(userId)}`, version, (v) => api.avatar(userId, v));
  }

  /** Server picture URL once loaded. */
  serverIcon(api: Api, version: number | null): string | undefined {
    return this.get(`${api.server}/server`, version, (v) => api.serverIcon(v));
  }

  private get(owner: string, version: number | null, load: (version: number) => Promise<Blob>): string | undefined {
    if (version === null) return undefined;
    const key = `${owner}:${String(version)}`;
    const url = this.urls.get(key);
    if (url !== undefined || this.pending.has(key)) return url;
    this.pending.add(key);
    load(version)
      .then((blob) => {
        const fresh = URL.createObjectURL(blob);
        const old = this.latest.get(owner);
        if (old && old.version < version) {
          URL.revokeObjectURL(old.url);
          this.urls.delete(`${owner}:${String(old.version)}`);
        }
        this.latest.set(owner, { version, url: fresh });
        this.urls.set(key, fresh);
      })
      .catch((err: unknown) => {
        // Keep initials.
        console.warn("picture", owner, err);
      })
      .finally(() => {
        this.pending.delete(key);
      });
    return undefined;
  }
}

export const avatars = new PictureCache();
