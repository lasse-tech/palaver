// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Link previews built by the sender (Open Graph / Twitter Card, thumbnail), sent with the message.
// Limits as server/internal/api/preview.go.

import { firstHref } from "./markdown";
import { parse } from "./markup";

export interface PreviewImage {
  /** image/webp, image/jpeg or image/png. */
  type: string;
  /** Base64. */
  data: string;
  width: number;
  height: number;
}

export interface LinkPreview {
  url: string;
  title?: string;
  description?: string;
  site?: string;
  image?: PreviewImage;
}

const maxUrl = 2048;
const maxTitle = 300;
const maxDescription = 500;
const maxSite = 100;
/** Bytes; below the server's 20 KiB. */
const imageBudget = 16 * 1024;
const maxImageBytes = 20 * 1024;
const maxImageSide = 2048;
const imageTypes = new Set(["image/webp", "image/jpeg", "image/png"]);

/** Code points, as the server counts runes. */
const codePoints = (s: string): string[] => Array.from(s);

const noMembers: readonly [] = [];

/** The first web link of a message text (links in code do not count). */
export function firstLink(text: string): string | null {
  return firstHref(parse(text, noMembers, 0).blocks, (href) => /^https?:\/\//i.test(href));
}

function clip(s: string | null | undefined, max: number): string | undefined {
  const t = s?.replace(/\s+/g, " ").trim();
  if (!t) return undefined;
  const chars = codePoints(t);
  return chars.length > max ? `${chars.slice(0, max - 1).join("")}…` : t;
}

function str(v: unknown, max: number): string | undefined {
  return typeof v === "string" && v.trim() && codePoints(v).length <= max ? v : undefined;
}

/** A received preview, validated: known fields, limits, http(s), raster images; null if unusable. */
export function sanitize(v: unknown): LinkPreview | null {
  if (typeof v !== "object" || v === null) return null;
  const o = v as Record<string, unknown>;
  const url = str(o.url, maxUrl);
  if (!url || !/^https?:\/\//i.test(url)) return null;
  const title = str(o.title, maxTitle);
  const description = str(o.description, maxDescription);
  if (!title && !description) return null;
  const out: LinkPreview = { url };
  const site = str(o.site, maxSite);
  if (title) out.title = title;
  if (description) out.description = description;
  if (site) out.site = site;
  const img = o.image;
  if (typeof img === "object" && img !== null) {
    const i = img as Record<string, unknown>;
    const { type, data, width, height } = i;
    if (
      typeof type === "string" &&
      imageTypes.has(type) &&
      typeof data === "string" &&
      /^[A-Za-z0-9+/]+={0,2}$/.test(data) &&
      data.length <= Math.ceil(maxImageBytes / 3) * 4 &&
      typeof width === "number" &&
      typeof height === "number" &&
      width >= 1 &&
      height >= 1 &&
      width <= maxImageSide &&
      height <= maxImageSide
    ) {
      out.image = { type, data, width, height };
    }
  }
  return out;
}

type Fields = Omit<LinkPreview, "url" | "image"> & { image?: string };

/** Reads the preview fields of a page. */
function fields(html: string, pageUrl: string): Fields {
  // Inert document: no scripts, no loads.
  const doc = new DOMParser().parseFromString(html, "text/html");
  const meta = (...keys: string[]): string | undefined => {
    for (const k of keys) {
      const c = doc.querySelector(`meta[property="${k}" i], meta[name="${k}" i]`)?.getAttribute("content");
      if (c?.trim()) return c;
    }
    return undefined;
  };
  const out: Fields = {};
  const title = clip(meta("og:title", "twitter:title") ?? doc.querySelector("title")?.textContent, maxTitle);
  const description = clip(meta("og:description", "twitter:description", "description"), maxDescription);
  const site = clip(meta("og:site_name", "application-name") ?? new URL(pageUrl).hostname, maxSite);
  if (description) out.description = description;
  const image = meta("og:image:secure_url", "og:image", "og:image:url", "twitter:image", "twitter:image:src");
  if (image) {
    try {
      const abs = new URL(image, pageUrl);
      if (abs.protocol === "https:" || abs.protocol === "http:") out.image = abs.toString();
    } catch {
      // Not a URL: no image.
    }
  }
  if (title) {
    out.title = title;
    if (site) out.site = site;
  } else if (!description && out.image && site) {
    // No title: site name as title.
    out.title = site;
  } else if (site) {
    out.site = site;
  }
  return out;
}

function toBase64(bytes: Uint8Array): string {
  let bin = "";
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(bin);
}

/** Scales the image down and re-encodes it (WebP, else JPEG) until it fits the budget. */
async function thumbnail(type: string, data: Uint8Array): Promise<PreviewImage | null> {
  let bitmap: ImageBitmap;
  try {
    bitmap = await createImageBitmap(new Blob([new Uint8Array(data)], { type }));
  } catch {
    return null;
  }
  try {
    for (const side of [480, 360, 240]) {
      const scale = Math.min(1, side / Math.max(bitmap.width, bitmap.height));
      const w = Math.max(1, Math.round(bitmap.width * scale));
      const h = Math.max(1, Math.round(bitmap.height * scale));
      const canvas = new OffscreenCanvas(w, h);
      const ctx = canvas.getContext("2d");
      if (!ctx) return null;
      ctx.drawImage(bitmap, 0, 0, w, h);
      for (const quality of [0.72, 0.55, 0.4]) {
        let blob = await canvas.convertToBlob({ type: "image/webp", quality });
        if (blob.type !== "image/webp") blob = await canvas.convertToBlob({ type: "image/jpeg", quality });
        if (blob.size <= imageBudget) {
          return { type: blob.type, data: toBase64(new Uint8Array(await blob.arrayBuffer())), width: w, height: h };
        }
      }
    }
    return null;
  } finally {
    bitmap.close();
  }
}

/** Whether this device can build previews (not the web client). */
export function canBuild(): boolean {
  return typeof window.palaver.fetchPage === "function" && typeof window.palaver.fetchImage === "function";
}

/** Builds the preview of a link; null if there is none to show. */
export async function build(url: string): Promise<LinkPreview | null> {
  const { fetchPage, fetchImage } = window.palaver;
  if (!fetchPage || !fetchImage) return null;
  const page = await fetchPage(url);
  if (!page) return null;
  const f = fields(page.html, page.url);
  if (!f.title && !f.description) return null;
  const out: LinkPreview = { url };
  if (f.title) out.title = f.title;
  if (f.description) out.description = f.description;
  if (f.site) out.site = f.site;
  if (f.image) {
    const img = await fetchImage(f.image);
    const thumb = img ? await thumbnail(img.type, img.data) : null;
    if (thumb) out.image = thumb;
  }
  return out;
}

/** The same preview without its image (to make a message fit). */
export function withoutImage(p: LinkPreview): LinkPreview {
  const out = { ...p };
  delete out.image;
  return out;
}
