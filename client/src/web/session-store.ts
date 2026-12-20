// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Web client sessions in IndexedDB, AES-GCM under a non-extractable key in the same database.
// docs/architecture.md, "Web client".

import { sessionList, type StoredSession } from "../shared/bridge";

const dbName = "palaver";
const store = "kv";
const keyId = "session-key";
const sessionId = "session";

interface Sealed {
  iv: Uint8Array<ArrayBuffer>;
  data: ArrayBuffer;
}

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(dbName, 1);
    req.onupgradeneeded = () => {
      req.result.createObjectStore(store);
    };
    req.onsuccess = () => {
      resolve(req.result);
    };
    req.onerror = () => {
      reject(req.error ?? new Error("indexedDB open failed"));
    };
  });
}

function request<T>(run: (s: IDBObjectStore) => IDBRequest, mode: IDBTransactionMode): Promise<T> {
  return open().then(
    (db) =>
      new Promise<T>((resolve, reject) => {
        const tx = db.transaction(store, mode);
        const req = run(tx.objectStore(store));
        tx.oncomplete = () => {
          db.close();
          resolve(req.result as T);
        };
        tx.onerror = () => {
          db.close();
          reject(tx.error ?? new Error("indexedDB transaction failed"));
        };
      }),
  );
}

const get = <T>(id: string): Promise<T | undefined> => request<T | undefined>((s) => s.get(id), "readonly");
const put = (id: string, value: unknown): Promise<unknown> => request((s) => s.put(value, id), "readwrite");
const remove = (id: string): Promise<unknown> => request((s) => s.delete(id), "readwrite");

/** The wrapping key, created on first use; never extractable. */
async function wrappingKey(): Promise<CryptoKey> {
  const existing = await get<CryptoKey>(keyId);
  if (existing) return existing;
  const key = await crypto.subtle.generateKey({ name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]);
  await put(keyId, key);
  return key;
}

export async function loadSessions(): Promise<StoredSession[]> {
  const sealed = await get<Sealed>(sessionId);
  if (!sealed) return [];
  try {
    const key = await wrappingKey();
    const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv: sealed.iv }, key, sealed.data);
    return sessionList(JSON.parse(new TextDecoder().decode(plain)));
  } catch {
    // Undecryptable: sessions dropped.
    await remove(sessionId);
    return [];
  }
}

/** Replaces the stored sessions; an empty list removes them. */
export async function saveSessions(sessions: StoredSession[]): Promise<void> {
  if (sessions.length === 0) {
    await remove(sessionId);
    return;
  }
  const key = await wrappingKey();
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const data = await crypto.subtle.encrypt(
    { name: "AES-GCM", iv },
    key,
    new TextEncoder().encode(JSON.stringify(sessions)),
  );
  await put(sessionId, { iv, data } satisfies Sealed);
}

export async function hasSession(): Promise<boolean> {
  return (await get<Sealed>(sessionId)) !== undefined;
}
