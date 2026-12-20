// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Compares lib/curves.ts with @noble/curves (older browsers) against WebCrypto: keys, secrets, signatures.
import assert from "node:assert/strict";

type Curves = typeof import("../src/renderer/lib/curves.ts");

/** A separate instance per query: each asks WebCrypto once. */
const load = (query: string) => import(`../src/renderer/lib/curves.ts?${query}`) as Promise<Curves>;
const native = await load("native");
assert.ok((await native.generateX25519(true)).privateKey instanceof CryptoKey, "WebCrypto not in use");

const { subtle } = globalThis.crypto;
// Own property over the prototype method.
Object.defineProperty(subtle, "generateKey", {
  configurable: true,
  value: () => Promise.reject(new DOMException("The operation is not supported.", "NotSupportedError")),
});
const soft = await load("soft");
assert.ok(!((await soft.generateX25519(true)).privateKey instanceof CryptoKey), "fallback not in use");
await soft.importSeed(new Uint8Array(32));
Reflect.deleteProperty(subtle, "generateKey");

const data = new TextEncoder().encode("palaver");
for (const { from, to } of [
  { from: native, to: soft },
  { from: soft, to: native },
]) {
  const a = await from.generateX25519(true);
  const pkcs8 = await from.exportPkcs8(a.privateKey);
  const same = await to.importPrivate("X25519", pkcs8, true);
  assert.deepEqual(await to.exportPkcs8(same), pkcs8);
  assert.deepEqual(await to.publicOf(same), a.publicKey);
  const b = await to.generateX25519(false);
  assert.deepEqual(await from.sharedSecret(a.privateKey, b.publicKey), await to.sharedSecret(b.privateKey, a.publicKey));
  await assert.rejects(from.exportPkcs8((await from.generateX25519(false)).privateKey));
  await assert.rejects(from.sharedSecret(a.privateKey, new Uint8Array(32)));

  const seed = crypto.getRandomValues(new Uint8Array(32));
  const signer = await from.importSeed(seed);
  const publicKey = await from.publicOf(signer);
  assert.deepEqual(await to.publicOf(await to.importSeed(seed)), publicKey);
  const sig = await from.signEd25519(signer, data);
  assert.equal(await to.verifyEd25519(publicKey, sig, data), true);
  assert.equal(await to.verifyEd25519(publicKey, sig, data.slice(1)), false);
}
console.log("check-curves: noble and WebCrypto agree");
