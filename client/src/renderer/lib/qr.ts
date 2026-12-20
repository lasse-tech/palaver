// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// QR codes as one SVG path of their dark modules (sign-in by QR code, lib/device-link.ts).

import { encode } from "uqr";

/** The code with its quiet zone (border); path: the dark modules. */
export interface DrawnQr {
  size: number;
  path: string;
}

export function drawQr(text: string): DrawnQr {
  const { data, size } = encode(text, { border: 2 });
  let path = "";
  data.forEach((row, y) => {
    row.forEach((dark, x) => {
      if (dark) path += `M${String(x)} ${String(y)}h1v1h-1z`;
    });
  });
  return { size, path };
}
