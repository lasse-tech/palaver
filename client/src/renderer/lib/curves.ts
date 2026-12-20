// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// X25519 and Ed25519: WebCrypto, or @noble/curves for a curve the browser lacks
// (X25519: Safari before 18.4, Chromium before 133; Ed25519: Safari before 17, Chromium before 137).
// Same bytes either way (docs/e2ee.md).

const subtle = globalThis.crypto.subtle;

type Bytes = Uint8Array<ArrayBuffer>;
type Curve = "X25519" | "Ed25519";

/** A private key @noble/curves works with: its 32 raw bytes. */
class SoftKey {
  readonly curve: Curve;
  readonly secret: Bytes;
  readonly extractable: boolean;

  constructor(curve: Curve, secret: Bytes, extractable: boolean) {
    this.curve = curve;
    this.secret = secret;
    this.extractable = extractable;
  }
}

/** An X25519 or Ed25519 private key. */
export type CurveKey = CryptoKey | SoftKey;

/** PKCS#8 headers (RFC 8410) before the 32-byte private key. */
const pkcs8Header: Record<Curve, Bytes> = {
  X25519: new Uint8Array([0x30, 0x2e, 0x02, 0x01, 0x00, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x6e, 0x04, 0x22, 0x04, 0x20]),
  Ed25519: new Uint8Array([0x30, 0x2e, 0x02, 0x01, 0x00, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x04, 0x22, 0x04, 0x20]),
};

const noble = () => import("@noble/curves/ed25519.js");

const support = new Map<Curve, Promise<boolean>>();

/** Whether WebCrypto knows the curve; asked once. */
function native(curve: Curve): Promise<boolean> {
  let known = support.get(curve);
  if (!known) {
    known = subtle.generateKey({ name: curve }, false, curve === "X25519" ? ["deriveBits"] : ["sign", "verify"]).then(
      () => true,
      (err: unknown) => {
        if (err instanceof DOMException && err.name === "NotSupportedError") return false;
        support.delete(curve);
        throw err;
      },
    );
    support.set(curve, known);
  }
  return known;
}

function toPkcs8(curve: Curve, secret: Bytes): Bytes {
  const out = new Uint8Array(48);
  out.set(pkcs8Header[curve]);
  out.set(secret, 16);
  return out;
}

function fromPkcs8(curve: Curve, pkcs8: Bytes): Bytes {
  if (pkcs8.length !== 48 || pkcs8Header[curve].some((b, i) => pkcs8[i] !== b)) {
    throw new DOMException(`not a ${curve} private key`, "DataError");
  }
  return pkcs8.slice(16);
}

/** A new X25519 key pair; the public key raw. */
export async function generateX25519(extractable: boolean): Promise<{ privateKey: CurveKey; publicKey: Bytes }> {
  if (await native("X25519")) {
    const pair = await subtle.generateKey({ name: "X25519" }, extractable, ["deriveBits"]);
    return { privateKey: pair.privateKey, publicKey: new Uint8Array(await subtle.exportKey("raw", pair.publicKey)) };
  }
  const { x25519 } = await noble();
  const { secretKey, publicKey } = x25519.keygen();
  return { privateKey: new SoftKey("X25519", secretKey, extractable), publicKey };
}

export async function importPrivate(curve: Curve, pkcs8: Bytes, extractable: boolean): Promise<CurveKey> {
  if (await native(curve)) {
    return subtle.importKey("pkcs8", pkcs8, { name: curve }, extractable, curve === "X25519" ? ["deriveBits"] : ["sign"]);
  }
  return new SoftKey(curve, fromPkcs8(curve, pkcs8), extractable);
}

/** An Ed25519 private key from its 32-byte seed. */
export function importSeed(seed: Bytes): Promise<CurveKey> {
  return importPrivate("Ed25519", toPkcs8("Ed25519", seed), true);
}

export async function exportPkcs8(key: CurveKey): Promise<Bytes> {
  if (!(key instanceof SoftKey)) return new Uint8Array(await subtle.exportKey("pkcs8", key));
  if (!key.extractable) throw new DOMException("key is not extractable", "InvalidAccessError");
  return toPkcs8(key.curve, key.secret);
}

/** The raw public key of an extractable private key (native: its JWK "x"). */
export async function publicOf(key: CurveKey): Promise<Bytes> {
  if (key instanceof SoftKey) {
    const { x25519, ed25519 } = await noble();
    return (key.curve === "X25519" ? x25519 : ed25519).getPublicKey(key.secret);
  }
  const jwk = await subtle.exportKey("jwk", key);
  const x = (jwk.x ?? "").replaceAll("-", "+").replaceAll("_", "/");
  return Uint8Array.from(atob(x + "=".repeat((4 - (x.length % 4)) % 4)), (c) => c.charCodeAt(0));
}

/** The X25519 shared secret; throws on a public key of small order, as WebCrypto does. */
export async function sharedSecret(key: CurveKey, peer: Bytes): Promise<Bytes> {
  if (key instanceof SoftKey) return (await noble()).x25519.getSharedSecret(key.secret, peer);
  const pub = await subtle.importKey("raw", peer, { name: "X25519" }, false, []);
  return new Uint8Array(await subtle.deriveBits({ name: "X25519", public: pub }, key, 256));
}

export async function signEd25519(key: CurveKey, data: Bytes): Promise<Bytes> {
  if (key instanceof SoftKey) return (await noble()).ed25519.sign(data, key.secret);
  return new Uint8Array(await subtle.sign("Ed25519", key, data));
}

/** False for a wrong signature; throws on a malformed key. */
export async function verifyEd25519(publicKey: Bytes, sig: Bytes, data: Bytes): Promise<boolean> {
  // zip215 off: the strict check of RFC 8032.
  if (!(await native("Ed25519"))) return (await noble()).ed25519.verify(sig, data, publicKey, { zip215: false });
  const key = await subtle.importKey("raw", publicKey, { name: "Ed25519" }, false, ["verify"]);
  return subtle.verify("Ed25519", key, sig, data);
}
