// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

/** How the sidebar head shows the server; the admin picks one (store.HeaderTemplates). */
export const headerTemplates = ["calm", "fibonacci", "seal", "switcher", "watermark"] as const;
export type HeaderTemplate = (typeof headerTemplates)[number];

export const isHeaderTemplate = (v: unknown): v is HeaderTemplate =>
  typeof v === "string" && (headerTemplates as readonly string[]).includes(v);
