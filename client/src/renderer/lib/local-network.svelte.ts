// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Android 17 (#17): a server in the local network needs ACCESS_LOCAL_NETWORK, for the WebView's own requests as much
// as for voice. Explains first (components/LocalNetworkPrompt, shown by App.svelte), then the system asks.

import { ClientError } from "./messages";

class LocalNetwork {
  /** The open explanation's answer; App.svelte shows LocalNetworkPrompt while set. */
  prompt = $state<((go: boolean) => void) | null>(null);
  /** One question for callers at the same time (several servers at start). */
  private asking: Promise<boolean> | null = null;

  /** Returns once the hosts may be reached; throws localNet.denied when the user says no. */
  async ensure(hosts: string[]): Promise<void> {
    const p = window.palaver;
    if (!p.localNetwork || !p.requestLocalNetwork) return;
    if ((await p.localNetwork(hosts)) !== "ask") return;
    const request = p.requestLocalNetwork;
    this.asking ??= this.ask(request).finally(() => {
      this.asking = null;
    });
    if (!(await this.asking)) throw new ClientError("localNet.denied");
  }

  private async ask(request: () => Promise<boolean>): Promise<boolean> {
    const go = await new Promise<boolean>((resolve) => {
      this.prompt = resolve;
    });
    this.prompt = null;
    return go && (await request());
  }
}

export const localNetwork = new LocalNetwork();
