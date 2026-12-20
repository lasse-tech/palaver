// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Required field validation for `novalidate` forms (#13).

type Field = HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement;

function requiredFields(form: HTMLFormElement): Field[] {
  return [...form.querySelectorAll<Field>("input[required], select[required], textarea[required]")];
}

const empty = (f: Field): boolean =>
  f instanceof HTMLInputElement && f.type === "checkbox" ? !f.checked : f.value.trim() === "";

/** Marks empty required fields (aria-invalid), focuses the first; true if all filled. */
export function checkRequired(form: HTMLFormElement): boolean {
  let first: Field | null = null;
  for (const f of requiredFields(form)) {
    const missing = empty(f);
    f.toggleAttribute("aria-invalid", missing);
    if (missing) first ??= f;
  }
  first?.focus();
  return first === null;
}

/** Unmarks filled fields; true while some remain marked. */
export function stillMissing(form: HTMLFormElement): boolean {
  let missing = false;
  for (const f of requiredFields(form)) {
    if (!empty(f)) f.removeAttribute("aria-invalid");
    else if (f.hasAttribute("aria-invalid")) missing = true;
  }
  return missing;
}
