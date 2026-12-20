// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Audio output for voice and event sounds.

/** Sets the output device ("": default); no-op without setSinkId. */
export async function setSink(el: HTMLMediaElement, deviceId: string): Promise<void> {
  if (!("setSinkId" in el)) return;
  try {
    await el.setSinkId(deviceId);
  } catch (err) {
    console.warn("audio output", err);
  }
}
