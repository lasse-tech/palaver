// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Fetches pages and images for link previews on the sender's device.
// Public https addresses only (the connection is pinned to the checked address), each redirect checked; size and time capped, no cookies.

import { type LookupAddress, type LookupOptions, lookup as dnsLookup } from "node:dns";
import type { IncomingHttpHeaders } from "node:http";
import { request as httpsRequest } from "node:https";
import { BlockList, isIP } from "node:net";
import { Readable } from "node:stream";

import type { FetchedImage, FetchedPage } from "../shared/bridge";

const timeoutMs = 8000;
const maxRedirects = 5;
/** Page read limit, in bytes. */
const maxPageBytes = 512 * 1024;
const maxImageBytes = 5 * 1024 * 1024;
const userAgent = "Mozilla/5.0 (compatible; Palaver link preview)";

const imageTypes = new Set(["image/jpeg", "image/png", "image/webp", "image/gif", "image/avif"]);

/** Blocked ranges: private, loopback, link-local, multicast, reserved. */
const blocked = new BlockList();
for (const [net, prefix] of [
  ["0.0.0.0", 8],
  ["10.0.0.0", 8],
  ["100.64.0.0", 10],
  ["127.0.0.0", 8],
  ["169.254.0.0", 16],
  ["172.16.0.0", 12],
  ["192.0.0.0", 24],
  ["192.168.0.0", 16],
  ["198.18.0.0", 15],
  ["224.0.0.0", 4],
  ["240.0.0.0", 4],
] as const) {
  blocked.addSubnet(net, prefix, "ipv4");
}
for (const [net, prefix] of [
  // Unspecified and IPv4-compatible (::a.b.c.d) addresses.
  ["::", 96],
  ["::1", 128],
  // NAT64 and 6to4 lead to IPv4 addresses, Teredo through a relay.
  ["64:ff9b::", 96],
  ["64:ff9b:1::", 48],
  ["2001::", 32],
  ["2002::", 16],
  ["fc00::", 7],
  ["fe80::", 10],
  ["fec0::", 10],
  ["ff00::", 8],
] as const) {
  blocked.addSubnet(net, prefix, "ipv6");
}

function isPublic(address: string): boolean {
  const mapped = /^::ffff:(\d+\.\d+\.\d+\.\d+)$/i.exec(address);
  if (mapped?.[1]) return !blocked.check(mapped[1], "ipv4");
  return !blocked.check(address, isIP(address) === 6 ? "ipv6" : "ipv4");
}

/** The URL if it is https without credentials and, for an IP literal, public. Names are checked at connect time. */
function httpsUrl(raw: string): URL | null {
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    return null;
  }
  if (url.protocol !== "https:" || url.username || url.password) return null;
  const host = url.hostname.replace(/^\[(.*)\]$/, "$1");
  return isIP(host) && !isPublic(host) ? null : url;
}

/**
 * The connection's own name lookup: every address of the name must be public, and the connection
 * uses exactly these answers, so a second resolution cannot differ (DNS rebinding). The URL keeps
 * the host name, so Host and TLS server name stay as they are.
 */
function pinnedLookup(
  hostname: string,
  options: LookupOptions,
  callback: (err: NodeJS.ErrnoException | null, address: string | LookupAddress[], family?: number) => void,
): void {
  dnsLookup(hostname, { ...options, all: true, verbatim: true }, (err, addresses) => {
    if (err) {
      callback(err, "");
      return;
    }
    if (addresses.length === 0 || !addresses.every((a) => isPublic(a.address))) {
      callback(Object.assign(new Error("blocked address"), { code: "EBLOCKED" }), "");
      return;
    }
    if (options.all) callback(null, addresses);
    else callback(null, addresses[0]?.address ?? "", addresses[0]?.family);
  });
}

/** A response as the readers below need it. */
interface Fetched {
  status: number;
  url: string;
  headers: IncomingHttpHeaders;
  body: ReadableStream<Uint8Array>;
  /** Drops the rest of the body. */
  cancel: () => void;
}

/** One GET over https with the pinned lookup; null on failure. */
function request(url: URL, accept: string, signal: AbortSignal): Promise<Fetched | null> {
  return new Promise((resolve) => {
    const req = httpsRequest(
      url,
      {
        method: "GET",
        lookup: pinnedLookup,
        signal,
        agent: false,
        headers: { "User-Agent": userAgent, Accept: accept, "Accept-Language": "de, en;q=0.8" },
      },
      (res) => {
        resolve({
          status: res.statusCode ?? 0,
          url: url.toString(),
          headers: res.headers,
          // Node's web stream type differs nominally from the DOM one.
          body: Readable.toWeb(res) as ReadableStream<Uint8Array>,
          cancel: () => {
            res.destroy();
          },
        });
      },
    );
    req.on("error", () => {
      resolve(null);
    });
    req.end();
  });
}

/** GET following redirects manually, https only, each target checked; null on failure. */
async function get(raw: string, accept: string): Promise<Fetched | null> {
  const signal = AbortSignal.timeout(timeoutMs);
  let target = raw;
  for (let hop = 0; hop <= maxRedirects; hop++) {
    const url = httpsUrl(target);
    if (!url) return null;
    const res = await request(url, accept, signal);
    if (!res) return null;
    const location = res.headers.location;
    if (res.status >= 300 && res.status < 400 && location) {
      res.cancel();
      try {
        target = new URL(location, url).toString();
      } catch {
        return null;
      }
      continue;
    }
    if (res.status < 200 || res.status >= 300) {
      res.cancel();
      return null;
    }
    return res;
  }
  return null;
}

/** Reads up to limit bytes; stop ends early. Over limit: null without stop, truncated with it. */
async function readCapped(
  res: Fetched,
  limit: number,
  stop?: (chunk: Uint8Array) => boolean,
): Promise<Uint8Array | null> {
  const reader = res.body.getReader();
  const chunks: Uint8Array[] = [];
  let size = 0;
  for (;;) {
    let part: ReadableStreamReadResult<Uint8Array>;
    try {
      part = await reader.read();
    } catch {
      return null;
    }
    if (part.done) break;
    chunks.push(part.value);
    size += part.value.length;
    if (stop?.(part.value)) {
      await reader.cancel();
      break;
    }
    if (size > limit) {
      await reader.cancel();
      if (!stop) return null;
      break;
    }
  }
  const out = new Uint8Array(Math.min(size, limit));
  let at = 0;
  for (const c of chunks) {
    const take = Math.min(c.length, out.length - at);
    out.set(c.subarray(0, take), at);
    at += take;
    if (at >= out.length) break;
  }
  return out;
}

/** Decodes HTML by header charset, meta charset, else UTF-8. */
function decodeHtml(bytes: Uint8Array, contentType: string): string {
  const fromHeader = /charset=["']?([\w-]+)/i.exec(contentType)?.[1];
  const head = new TextDecoder("latin1").decode(bytes.subarray(0, 2048));
  const fromMeta = /<meta[^>]+charset=["']?([\w-]+)/i.exec(head)?.[1];
  try {
    return new TextDecoder(fromHeader ?? fromMeta ?? "utf-8").decode(bytes);
  } catch {
    return new TextDecoder("utf-8").decode(bytes);
  }
}

export async function fetchPage(url: string): Promise<FetchedPage | null> {
  const res = await get(url, "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1");
  if (!res) return null;
  const type = res.headers["content-type"] ?? "";
  if (!/^(text\/html|application\/xhtml\+xml)/i.test(type)) {
    res.cancel();
    return null;
  }
  // Stops after </head>.
  const ended = (chunk: Uint8Array): boolean => /<\/head\s*>/i.test(new TextDecoder("latin1").decode(chunk));
  const bytes = await readCapped(res, maxPageBytes, ended);
  if (!bytes) return null;
  return { url: res.url, html: decodeHtml(bytes, type) };
}

export async function fetchImage(url: string): Promise<FetchedImage | null> {
  const res = await get(url, "image/webp,image/avif,image/jpeg,image/png,image/gif;q=0.8");
  if (!res) return null;
  const type = (res.headers["content-type"] ?? "").split(";")[0]?.trim().toLowerCase() ?? "";
  if (!imageTypes.has(type)) {
    res.cancel();
    return null;
  }
  const data = await readCapped(res, maxImageBytes);
  return data ? { type, data } : null;
}
