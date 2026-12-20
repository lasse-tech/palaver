// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Stored login sessions, one per server: session.json in userData, encrypted with the OS keyring.

import { chmod, readFile, rename, rm, writeFile } from "node:fs/promises";
import path from "node:path";

import { app, safeStorage } from "electron";

import type { SessionStorageInfo, StoredSession } from "../shared/bridge";

const sessionFile = (): string => path.join(app.getPath("userData"), "session.json");
/** The last session file that could not be read; restorable by renaming it back. */
const unreadableFile = (): string => path.join(app.getPath("userData"), "session.json.unreadable");

/**
 * On-disk sessions; `secret` is the StoredSession list as JSON. Older files hold one session: `server` in plain
 * text, `secret` (token and identity as JSON) or, older still, `token`.
 */
interface SessionFile {
  server?: string;
  secret?: string;
  token?: string;
  encrypted: boolean;
}

/** Secret of a single-session file. */
interface LegacySecret {
  token: string;
  identity: string | null;
}

let keyring: Promise<boolean> | null = null;
/** Async safeStorage probe, cached; the sync API blocks without a Secret Service (#5). */
export const keyringAvailable = (): Promise<boolean> => (keyring ??= safeStorage.isAsyncEncryptionAvailable());

let sessionStorage: SessionStorageInfo = { protection: "", backend: "" };

/** How the last session was stored. */
export const sessionStorageInfo = (): SessionStorageInfo => sessionStorage;

/** Linux: ciphertext made with Chromium's built-in key ("v10") instead of a keyring key ("v11"). */
function builtInKey(ciphertext: Buffer): boolean {
  return process.platform === "linux" && ciphertext.subarray(0, 3).toString("latin1") !== "v11";
}

/** Bumped by every save; a stale save is dropped. */
let sessionGeneration = 0;

export async function loadSessions(): Promise<StoredSession[]> {
  let raw: string;
  try {
    raw = await readFile(sessionFile(), "utf8");
  } catch {
    return [];
  }
  try {
    const f = JSON.parse(raw) as SessionFile;
    let stored = f.secret ?? f.token ?? "";
    // Re-save: rotated keyring key, built-in key, old format, or stored plain while a keyring is there now.
    let reEncrypt = f.server !== undefined || (!f.encrypted && (await keyringAvailable()));
    if (f.encrypted) {
      const ciphertext = Buffer.from(stored, "base64");
      const d = await safeStorage.decryptStringAsync(ciphertext);
      stored = d.result;
      reEncrypt ||= d.shouldReEncrypt || builtInKey(ciphertext);
    }
    sessionStorage = { protection: f.encrypted ? "keyring" : "none", backend: storageBackend() };
    const sessions = f.server === undefined ? (JSON.parse(stored) as StoredSession[]) : [legacy(f.server, f, stored)];
    if (reEncrypt) {
      saveSessions(sessions).catch((err: unknown) => {
        console.warn("re-encrypt sessions", err);
      });
    }
    return sessions;
  } catch (err) {
    // Unreadable or undecryptable (e.g. keyring not unlocked yet): kept aside, a new sign-in starts a new file.
    console.warn("unreadable sessions, kept as", unreadableFile(), err);
    await rename(sessionFile(), unreadableFile()).catch((e: unknown) => {
      console.warn("keep unreadable sessions", e);
    });
    return [];
  }
}

/** The session of a single-session file. */
function legacy(server: string, f: SessionFile, stored: string): StoredSession {
  if (f.secret === undefined) return { server, token: stored, identity: null };
  const secret = JSON.parse(stored) as LegacySecret;
  return { server, token: secret.token, identity: secret.identity };
}

/** Saves in progress; quitting waits for them. */
export const pendingSaves = new Set<Promise<void>>();

/** Replaces the stored sessions; an empty list removes the file. */
export function saveSessions(sessions: StoredSession[]): Promise<void> {
  const save = writeSessions(sessions).finally(() => pendingSaves.delete(save));
  pendingSaves.add(save);
  return save;
}

async function writeSessions(sessions: StoredSession[]): Promise<void> {
  const generation = ++sessionGeneration;
  if (sessions.length === 0) {
    sessionStorage = { protection: "", backend: "" };
    await rm(sessionFile(), { force: true });
    return;
  }
  const plain = JSON.stringify(sessions);
  let secret = plain;
  let encrypted = false;
  if (await keyringAvailable()) {
    const ciphertext = await safeStorage.encryptStringAsync(plain);
    if (!builtInKey(ciphertext)) {
      secret = ciphertext.toString("base64");
      encrypted = true;
    }
  }
  // Saved again meanwhile.
  if (generation !== sessionGeneration) return;
  const f: SessionFile = { secret, encrypted };
  await writeFile(sessionFile(), JSON.stringify(f), { mode: 0o600 });
  // The mode applies only to a new file.
  await chmod(sessionFile(), 0o600);
  sessionStorage = { protection: encrypted ? "keyring" : "none", backend: storageBackend() };
}

/** The keyring in use: macOS Keychain, Windows DPAPI, or the Linux backend. */
function storageBackend(): string {
  if (process.platform === "darwin") return "keychain";
  if (process.platform === "win32") return "dpapi";
  return safeStorage.getSelectedStorageBackend();
}
