// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// User-facing texts for server error codes and device errors.

import { ApiError } from "./api";
import { maxFileBytes, maxFiles } from "./attachments";
import { avatarTextParams } from "./avatar.svelte";
import { isKey, type Key, t } from "./i18n.svelte";

/** Client-side error; text from the catalogue. */
export class ClientError extends Error {
  constructor(readonly key: Key) {
    super(key);
  }
}

/** Attachment limits for error texts. */
const fileTextParams = { fileMb: maxFileBytes / 1024 / 1024, files: maxFiles };

/** UI-language message for an API client or LiveKit error. */
export function errorText(err: unknown, params: Record<string, string | number> = {}): string {
  if (err instanceof ClientError) return t(err.key);
  if (err instanceof ApiError) {
    const key = `error.${err.code}`;
    // Proxy error page (e.g. 502) vs. other answers.
    return isKey(key)
      ? t(key, { ...avatarTextParams, ...fileTextParams, status: err.status, ...params })
      : t("error.unknown", { code: err.code });
  }
  if (err instanceof DOMException) {
    switch (err.name) {
      case "NotAllowedError":
        return t("error.notAllowed");
      case "NotFoundError":
        return t("error.noMicrophone");
      case "NotReadableError":
        return t("error.deviceBusy");
    }
  }
  return t("error.unexpected", { detail: errorDetail(err) });
}

/** Short error detail (name: message), max 160 chars. */
function errorDetail(err: unknown): string {
  const detail = err instanceof Error ? `${err.name}: ${err.message}` : String(err);
  return detail.length > 160 ? `${detail.slice(0, 159)}…` : detail;
}
