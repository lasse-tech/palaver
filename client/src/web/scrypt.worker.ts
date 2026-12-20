// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// scrypt worker for the web client: N = 2^17, r = 8, p = 1, 32 bytes, NFKC (as MasterKey.kt).

import { scryptAsync } from "@noble/hashes/scrypt.js";

interface Request {
  password: string;
  salt: Uint8Array;
}

addEventListener("message", (event: MessageEvent<Request>) => {
  const { password, salt } = event.data;
  scryptAsync(password.normalize("NFKC"), salt, { N: 2 ** 17, r: 8, p: 1, dkLen: 32 }).then(
    (key) => {
      postMessage({ key }, { transfer: [key.buffer] });
    },
    (err: unknown) => {
      postMessage({ error: String(err) });
    },
  );
});
