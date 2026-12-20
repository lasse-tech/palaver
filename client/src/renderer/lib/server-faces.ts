// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Name and picture of each server in the rail, kept on this device: a signed-out server (the picture needs a sign-in)
// still shows them, also after a restart.

/** What the rail shows of a server. */
export interface ServerFace {
  name: string;
  /** Picture version the copy was made from; null: no picture. */
  version: number | null;
  /** Small PNG as data URL. */
  icon: string | null;
}

const storeKey = "palaver.server-faces";
/** Rail pictures are at most 44 px high and three times as wide; twice that for dense screens. */
const maxHeight = 88;
const maxWidth = maxHeight * 3;

function readAll(): Record<string, ServerFace> {
  try {
    return JSON.parse(localStorage.getItem(storeKey) ?? "{}") as Record<string, ServerFace>;
  } catch {
    return {};
  }
}

function writeAll(faces: Record<string, ServerFace>): void {
  try {
    localStorage.setItem(storeKey, JSON.stringify(faces));
  } catch {
    // Without storage: initials after a restart.
  }
}

/** The kept face of a server, if any. */
export function faceOf(server: string): ServerFace | null {
  return readAll()[server] ?? null;
}

/** Drops a server's face (removed from the rail). */
export function forgetFace(server: string): void {
  const faces = readAll();
  if (!(server in faces)) return;
  writeAll(Object.fromEntries(Object.entries(faces).filter(([key]) => key !== server)));
}

/** Keeps a server's name and, once loaded, a small copy of its picture (src: the loaded picture's URL). */
export async function keepFace(server: string, name: string, version: number | null, src: string | undefined): Promise<void> {
  const old = readAll()[server];
  if (old?.name === name && old.version === version && (version === null || old.icon !== null)) return;
  if (version !== null && src === undefined) {
    // Picture still loading: the name now, the picture with the next call.
    if (old?.name !== name) store(server, { name, version: old?.version ?? null, icon: old?.icon ?? null });
    return;
  }
  const icon = src === undefined ? null : await shrink(src);
  store(server, { name, version: icon === null ? null : version, icon });
}

function store(server: string, face: ServerFace): void {
  writeAll({ ...readAll(), [server]: face });
}

/** The picture scaled down to the rail's size, as PNG data URL; null if it cannot be drawn. */
async function shrink(src: string): Promise<string | null> {
  const img = new Image();
  img.src = src;
  try {
    await img.decode();
  } catch {
    return null;
  }
  const scale = Math.min(1, maxHeight / img.naturalHeight, maxWidth / img.naturalWidth);
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(img.naturalWidth * scale));
  canvas.height = Math.max(1, Math.round(img.naturalHeight * scale));
  const context = canvas.getContext("2d");
  if (!context) return null;
  context.drawImage(img, 0, 0, canvas.width, canvas.height);
  return canvas.toDataURL("image/png");
}
