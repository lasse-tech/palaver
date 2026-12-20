// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Desktop window size: sign-in (480 x 740) or the app's saved size (Bridge.windowShape).

/** The sign-in window's size. */
const signInSize = { width: 480, height: 740 };

/** Sign-in, registration, unlock: the sign-in window size. */
export function signInWindow(): void {
  const shape = window.palaver.windowShape;
  if (!shape) return;
  void shape({ kind: "compact", ...signInSize });
}

/** The app is shown: saved window size. */
export function appWindow(): void {
  const shape = window.palaver.windowShape;
  if (!shape) return;
  void shape({ kind: "main" });
}
