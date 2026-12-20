// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Sortable list action: drag and drop or Alt+Up/Down on entries with data-sort-id.
// onmove gets the new order; the caller applies it.

import type { Action } from "svelte/action";

export interface SortableOptions {
  /** Drag group; entries never cross groups. */
  group: string;
  /** All entries in their current order, also those not shown. */
  ids: number[];
  /** Off: no drop, no keys. */
  enabled: boolean;
  onmove: (ids: number[]) => void;
}

const idOf = (el: Element | null): number | null => {
  const item = el?.closest<HTMLElement>("[data-sort-id]");
  return item ? Number(item.dataset.sortId) : null;
};

/** ids with id moved before or after target. */
export function moved(ids: number[], id: number, target: number, after: boolean): number[] {
  if (id === target) return ids;
  const out = ids.filter((x) => x !== id);
  const at = out.indexOf(target);
  if (at < 0) return ids;
  out.splice(after ? at + 1 : at, 0, id);
  return out;
}

export const sortable: Action<HTMLElement, SortableOptions> = (node, initial) => {
  let opts = initial;
  const type = () => `application/x-palaver-sort-${opts.group}`;
  let dragged: number | null = null;
  let marked: HTMLElement | null = null;
  /** Entry to refocus after a keyboard move. */
  let refocus: number | null = null;

  const item = (id: number) => node.querySelector<HTMLElement>(`[data-sort-id="${String(id)}"]`);

  function mark(el: HTMLElement | null, after = false): void {
    marked?.classList.remove("sort-before", "sort-after");
    marked = el;
    el?.classList.add(after ? "sort-after" : "sort-before");
  }

  function end(): void {
    if (dragged !== null) item(dragged)?.classList.remove("sort-dragging");
    dragged = null;
    mark(null);
  }

  /** The entry under the pointer and whether the drop goes after it. */
  function target(e: DragEvent): { el: HTMLElement; id: number; after: boolean } | null {
    const el = (e.target as Element | null)?.closest<HTMLElement>("[data-sort-id]");
    if (!el || !node.contains(el)) return null;
    const r = el.getBoundingClientRect();
    return { el, id: Number(el.dataset.sortId), after: e.clientY > r.top + r.height / 2 };
  }

  function dragstart(e: DragEvent): void {
    const id = idOf(e.target as Element | null);
    if (!opts.enabled || id === null || !e.dataTransfer) return;
    dragged = id;
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData(type(), String(id));
    item(id)?.classList.add("sort-dragging");
  }

  function dragover(e: DragEvent): void {
    if (dragged === null || !e.dataTransfer?.types.includes(type())) return;
    const t = target(e);
    if (!t) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "move";
    mark(t.id === dragged ? null : t.el, t.after);
  }

  function dragleave(e: DragEvent): void {
    if (!node.contains(e.relatedTarget as Node | null)) mark(null);
  }

  function drop(e: DragEvent): void {
    if (dragged === null || !e.dataTransfer?.types.includes(type())) return;
    const t = target(e);
    e.preventDefault();
    const id = dragged;
    end();
    if (!t) return;
    const next = moved(opts.ids, id, t.id, t.after);
    if (next !== opts.ids) opts.onmove(next);
  }

  function keydown(e: KeyboardEvent): void {
    if (!opts.enabled || !e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    const id = idOf(e.target as Element | null);
    if (id === null) return;
    e.preventDefault();
    const at = opts.ids.indexOf(id);
    const neighbour = at < 0 ? undefined : opts.ids[at + (e.key === "ArrowUp" ? -1 : 1)];
    if (neighbour === undefined) return;
    refocus = id;
    opts.onmove(moved(opts.ids, id, neighbour, e.key === "ArrowDown"));
  }

  node.addEventListener("dragstart", dragstart);
  node.addEventListener("dragover", dragover);
  node.addEventListener("dragleave", dragleave);
  node.addEventListener("drop", drop);
  node.addEventListener("dragend", end);
  node.addEventListener("keydown", keydown);

  return {
    update(next) {
      opts = next;
      if (refocus === null) return;
      const el = item(refocus);
      refocus = null;
      // Restores focus lost by the DOM move.
      if (el && !el.contains(document.activeElement)) el.querySelector<HTMLElement>("button")?.focus();
    },
    destroy() {
      node.removeEventListener("dragstart", dragstart);
      node.removeEventListener("dragover", dragover);
      node.removeEventListener("dragleave", dragleave);
      node.removeEventListener("drop", drop);
      node.removeEventListener("dragend", end);
      node.removeEventListener("keydown", keydown);
    },
  };
};
