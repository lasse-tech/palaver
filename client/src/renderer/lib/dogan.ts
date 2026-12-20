// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Dogan (docs/dogan.md) consent state.

/** Version of the consent text (dogan.consent* in lib/i18n/); matches consentText in server/internal/api/dogan.go. */
export const doganConsentText = 2;

/** Version of the listing text (dogan.listing* in lib/i18n/); matches listingText in server/internal/api/dogan.go. */
export const doganListingText = 4;

/** Dogan's public list of outposts. */
export const outpostsUrl = "https://palaver.social/outposts.html";

/** Servers whose owner chose "later" in this run. */
const later = new Set<string>();

export function askLater(server: string): void {
  later.add(server);
}

export function askedLater(server: string): boolean {
  return later.has(server);
}
