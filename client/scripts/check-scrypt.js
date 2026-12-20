// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Compares @noble/hashes scrypt (web) with Node's crypto.scrypt (desktop), incl. NFKC.
import { scryptSync } from "node:crypto";

import { scrypt } from "@noble/hashes/scrypt.js";

const password = "Pásswﬁrt ﬁ ①"; // combining accent, ligatures, circled digit
const salt = Uint8Array.from({ length: 16 }, (_, i) => i * 7 + 1);
const params = { N: 2 ** 17, r: 8, p: 1 };

const node = scryptSync(password.normalize("NFKC"), salt, 32, { ...params, maxmem: 256 * 1024 * 1024 });
const noble = scrypt(password.normalize("NFKC"), salt, { ...params, dkLen: 32 });

if (Buffer.compare(node, Buffer.from(noble)) !== 0) {
  console.error(`check-scrypt: noble ${Buffer.from(noble).toString("hex")} != node ${node.toString("hex")}`);
  process.exit(1);
}
console.log(`check-scrypt: noble and node agree (${node.toString("hex").slice(0, 16)}…)`);
