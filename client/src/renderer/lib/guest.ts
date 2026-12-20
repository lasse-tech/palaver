// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Guest entry (#170), web client only: the invite code comes in the URL fragment
// (#guest=…, never sent to the server), the guest token lives in sessionStorage
// (gone with the tab).

const tokenKey = "palaver.guestToken";

export interface GuestEntry {
  /** Invite code from the link; null: none. */
  code: string | null;
  /** Token of a guest session in this tab; null: none. */
  token: string | null;
}

function stored(): string | null {
  try {
    return sessionStorage.getItem(tokenKey);
  } catch {
    return null;
  }
}

/** The guest entry of this page load; null: the normal app. Removes the code from the address bar. */
export function guestEntry(): GuestEntry | null {
  // Web client only: it alone has a fixed server.
  if (!window.palaver.server) return null;
  const code = new URLSearchParams(location.hash.slice(1)).get("guest") ?? "";
  const token = stored();
  if (code === "" && token === null) return null;
  if (code !== "") history.replaceState(null, "", location.pathname + location.search);
  return { code: code === "" ? null : code, token };
}

/** A guest link opened in a tab that is already loaded (only the fragment changes): reload into the guest view. */
export function watchGuestLinks(): void {
  if (!window.palaver.server) return;
  window.addEventListener("hashchange", () => {
    if (new URLSearchParams(location.hash.slice(1)).has("guest")) location.reload();
  });
}

export function saveGuestToken(token: string | null): void {
  try {
    if (token) sessionStorage.setItem(tokenKey, token);
    else sessionStorage.removeItem(tokenKey);
  } catch {
    // Private mode: the session lasts until reload.
  }
}
