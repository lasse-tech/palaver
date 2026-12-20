// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Tab stays inside an open dialog or popover (#133): the page behind it must not take focus, least of all from a
// controller (Xbox), which moves focus without seeing where.

/** What can take focus with Tab. */
export const focusable =
  'button:not(:disabled), [href], input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])';

/** Keeps Tab and Shift+Tab inside `container`; call from its keydown handler. */
export function trapTab(e: KeyboardEvent, container: HTMLElement | undefined): void {
  if (e.key !== "Tab" || !container) return;
  const all = [...container.querySelectorAll<HTMLElement>(focusable)].filter((el) => el.offsetParent !== null);
  const first = all[0];
  const last = all.at(-1);
  if (!first || !last) {
    e.preventDefault();
    return;
  }
  const at = document.activeElement;
  if (!(at instanceof HTMLElement) || !container.contains(at)) {
    e.preventDefault();
    (e.shiftKey ? last : first).focus();
  } else if (e.shiftKey && at === first) {
    e.preventDefault();
    last.focus();
  } else if (!e.shiftKey && at === last) {
    e.preventDefault();
    first.focus();
  }
}
