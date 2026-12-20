// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Account flows (docs/e2ee.md): sign in, create keys, unlock, recover.

import { Api, ApiError, type KeysPayload, type SessionResponse } from "./api";
import {
  type BackupKey,
  fromBase64,
  type Identity,
  newBackupKey,
  newIdentity,
  newSalt,
  openWithBackupKey,
  parseBackupKey,
  passwordKeys,
  recoveryEntry,
  toBase64,
  unwrapIdentity,
  wrapIdentity,
} from "./e2ee";

/** How many backup keys an account gets. */
const backupKeyCount = 5;

/** Password rules, in characters as people count them (graphemes). */
export const passwordLength = { min: 8, max: 256 };

const graphemes = new Intl.Segmenter();

/** How a password breaks passwordLength, or null when it follows it. */
export function passwordProblem(password: string): "short" | "long" | null {
  const n = [...graphemes.segment(password)].length;
  if (n < passwordLength.min) return "short";
  return n > passwordLength.max ? "long" : null;
}

/** Whether a password follows passwordLength. */
export function passwordFits(password: string): boolean {
  return passwordProblem(password) === null;
}

/** Freshly generated keys, ready to send and to show. */
export interface PreparedKeys {
  authKey: string;
  payload: KeysPayload;
  identity: Identity;
  backupKeys: BackupKey[];
}

/** Generates identity, backup keys and the login secret for a password. */
export async function prepareKeys(password: string): Promise<PreparedKeys> {
  const salt = newSalt();
  const { authKey, wrapKey } = await passwordKeys(password, salt);
  const identity = await newIdentity();
  const { backupKeys, recovery } = await prepareBackupKeys(identity);
  return {
    authKey,
    identity,
    backupKeys,
    payload: {
      salt: toBase64(salt),
      public_key: toBase64(identity.publicKey),
      wrapped_private_key: toBase64(await wrapIdentity(identity, wrapKey)),
      recovery,
    },
  };
}

/** The backup keys as a text file to keep. */
export function backupKeysText(username: string, server: string, keys: BackupKey[], heading: string): string {
  return [heading, "", `${username} @ ${server}`, "", ...keys.map((k, i) => `${String(i + 1)}. ${k.code}`), ""].join(
    "\n",
  );
}

/** Signed in; identity null means it still has to be unlocked on this device. */
export interface SignedIn {
  api: Api;
  token: string;
  identity: Identity | null;
}

/** Signs in with username and password, unlocking the identity key. */
export async function signIn(server: string, username: string, password: string): Promise<SignedIn> {
  const anon = new Api(server);
  const { salt } = await anon.loginParams(username);
  const { authKey, wrapKey } = await passwordKeys(password, fromBase64(salt));
  const res = await anon.login(username, authKey);
  const api = anon.withToken(res.token);
  return { api, token: res.token, identity: await fetchIdentity(api, wrapKey) };
}

async function fetchIdentity(api: Api, wrapKey: CryptoKey): Promise<Identity> {
  const { wrapped_private_key } = await api.myKeys();
  if (!wrapped_private_key) throw new ApiError("keys_missing", 0);
  return unwrapIdentity(fromBase64(wrapped_private_key), wrapKey);
}

/** Unlocks the identity on this device with the password (signed in already). */
export async function unlock(api: Api, username: string, password: string): Promise<Identity> {
  const { salt } = await api.loginParams(username);
  const { wrapKey } = await passwordKeys(password, fromBase64(salt));
  try {
    return await fetchIdentity(api, wrapKey);
  } catch (err) {
    if (err instanceof ApiError) throw err;
    throw new ApiError("wrong_password", 0); // AES-GCM failed: wrong password
  }
}

/** Runs a password-confirmed request; invalid_credentials becomes wrong_password. */
async function withPassword(request: Promise<void>): Promise<void> {
  try {
    await request;
  } catch (err) {
    if (err instanceof ApiError && err.code === "invalid_credentials") throw new ApiError("wrong_password", err.status);
    throw err;
  }
}

/** The login secret of the current password; checked by the server. */
async function currentAuthKey(api: Api, username: string, password: string): Promise<string> {
  const { salt } = await api.loginParams(username);
  return (await passwordKeys(password, fromBase64(salt))).authKey;
}

/** Sets a new password: new salt, login secret and wrapped identity; other sessions end. */
export async function changePassword(
  api: Api,
  username: string,
  identity: Identity,
  current: string,
  next: string,
): Promise<void> {
  const currentKey = await currentAuthKey(api, username, current);
  const salt = newSalt();
  const { authKey, wrapKey } = await passwordKeys(next, salt);
  await withPassword(
    api.changePassword({
      current_auth_key: currentKey,
      salt: toBase64(salt),
      auth_key: authKey,
      wrapped_private_key: toBase64(await wrapIdentity(identity, wrapKey)),
    }),
  );
}

/** Five new backup keys for an identity, to show before they replace the old ones. */
export async function prepareBackupKeys(
  identity: Identity,
): Promise<{ backupKeys: BackupKey[]; recovery: KeysPayload["recovery"] }> {
  const backupKeys = Array.from({ length: backupKeyCount }, newBackupKey);
  const entries = await Promise.all(backupKeys.map((k) => recoveryEntry(identity, k)));
  return {
    backupKeys,
    recovery: entries.map((r) => ({ verifier: toBase64(r.verifier), wrapped_private_key: toBase64(r.wrapped) })),
  };
}

/** Deletes the own account (and with deleteMessages its messages); the password confirms it. */
export async function deleteAccount(
  api: Api,
  username: string,
  password: string,
  deleteMessages: boolean,
): Promise<void> {
  await withPassword(api.deleteMe(await currentAuthKey(api, username, password), deleteMessages));
}

/** Replaces all backup keys; the password confirms it. */
export async function replaceBackupKeys(
  api: Api,
  username: string,
  password: string,
  recovery: KeysPayload["recovery"],
): Promise<void> {
  await withPassword(api.replaceBackupKeys(await currentAuthKey(api, username, password), recovery));
}

/** Registers with prepared keys. */
export function register(
  server: string,
  invite: string,
  username: string,
  displayName: string,
  keys: PreparedKeys,
  privacyAccepted: boolean,
): Promise<SessionResponse> {
  return new Api(server).register(invite, username, displayName, keys.authKey, keys.payload, privacyAccepted);
}

/** The server's rule for usernames (usernamePattern in palaverd). */
const usernamePattern = /^[A-Za-z0-9_.-]{3,32}$/;

/** What is wrong with a username, or null. */
export function usernameProblem(username: string): "length" | "chars" | null {
  if (username.length < 3 || username.length > 32) return "length";
  return usernamePattern.test(username) ? null : "chars";
}

/** German umlauts written out before other accents are dropped (as palaverd's usernameBase). */
const umlauts: Record<string, string> = { ä: "ae", ö: "oe", ü: "ue", Ä: "Ae", Ö: "Oe", Ü: "Ue", ß: "ss", ẞ: "Ss" };

/** A username from a display name, as palaverd's usernameBase ("Jürgen Weiß" → "juergen.weiss", #126). */
export function usernameFrom(displayName: string): string {
  const plain = displayName
    .replace(/[äöüÄÖÜßẞ]/g, (c) => umlauts[c] ?? c)
    .normalize("NFD")
    .replace(/\p{Mn}/gu, "")
    .toLowerCase();
  let out = "";
  let sep = "";
  for (const c of plain) {
    if (/^[a-z0-9]$/.test(c)) {
      if (sep && out) out += sep;
      sep = "";
      out += c;
    } else if (c === "-" || c === "_") {
      sep = c;
    } else if (!sep) {
      sep = ".";
    }
  }
  if (out.length < 2) return "user";
  const name = out.slice(0, 32).replace(/[._-]+$/, "");
  return name.length < 3 ? `${name}1` : name;
}

/** Signs in with a backup key (used up) and sets a new password. */
export async function recover(
  server: string,
  username: string,
  backupKey: string,
  newPassword: string,
): Promise<SignedIn> {
  const key = parseBackupKey(backupKey);
  if (!key) throw new ApiError("invalid_backup_key", 0);
  const anon = new Api(server);
  const { codes } = await anon.recoveryParams(username);
  for (const c of codes) {
    const opened = await openWithBackupKey(key, fromBase64(c.wrapped_private_key));
    if (!opened) continue;
    const salt = newSalt();
    const { authKey, wrapKey } = await passwordKeys(newPassword, salt);
    const res = await anon.recover({
      username,
      code_id: c.id,
      verifier: toBase64(opened.verifier),
      salt: toBase64(salt),
      auth_key: authKey,
      wrapped_private_key: toBase64(await wrapIdentity(opened.identity, wrapKey)),
    });
    return { api: anon.withToken(res.token), token: res.token, identity: opened.identity };
  }
  throw new ApiError("invalid_backup_key", 0);
}
