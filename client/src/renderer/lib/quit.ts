// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Tasks before the desktop app quits, run by App.svelte's quit hook.

const tasks = new Set<() => Promise<void>>();

/** Runs task when the app quits; returns the function that removes it again. */
export function beforeQuit(task: () => Promise<void>): () => void {
  tasks.add(task);
  return () => {
    tasks.delete(task);
  };
}

/** Runs every registered task at once; failures are only logged. */
export async function runBeforeQuit(): Promise<void> {
  await Promise.all(
    [...tasks].map((task) =>
      task().catch((err: unknown) => {
        console.warn("before quit", err);
      }),
    ),
  );
}
