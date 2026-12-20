// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { Member, Presence, Role } from "./api";
import type { MainContext } from "./main-context";

export interface OpenProfile {
  member: Member;
  anchor: HTMLElement;
  placement: "left" | "right";
  /** The trigger: "list:<id>", "chat:<message>", "voice:<identity>", "me". */
  key: string;
}

/** The open profile popover (ProfilePopover) and its triggers. */
export class Profiles {
  open = $state<OpenProfile | null>(null);
  /** Role names for the card (admins only). */
  roles = $state<Role[]>([]);

  readonly #ctx: MainContext;
  readonly #reported: () => Presence;

  /** reported: the own status last reported. */
  constructor(ctx: MainContext, reported: () => Presence) {
    this.#ctx = ctx;
    this.#reported = reported;
  }

  /** The open profile's trigger key. */
  readonly key = $derived.by(() => this.open?.key ?? null);

  /** Opens a member's profile at its trigger; the same trigger again closes it. */
  async show(m: Member, anchor: HTMLElement, placement: "left" | "right", key: string): Promise<void> {
    if (this.open?.key === key) {
      this.open = null;
      return;
    }
    this.open = { member: m, anchor, placement, key };
    this.roles = [];
    if (!this.#ctx.can("admin")) return;
    try {
      this.roles = await this.#ctx.api.roles();
    } catch (err) {
      console.warn("roles", err);
    }
  }

  /** A name in a sidebar voice channel. */
  person(identity: string, anchor: HTMLElement): void {
    const member = this.#ctx.members.find((m) => String(m.id) === identity);
    if (member) void this.show(member, anchor, "right", `voice:${identity}`);
  }

  /** An author's name in a chat. */
  author(authorId: number, anchor: HTMLElement, messageId: number): void {
    const member = this.#ctx.members.find((m) => m.id === authorId);
    if (member) void this.show(member, anchor, "right", `chat:${String(messageId)}`);
  }

  /** The own profile; from the account while pending (not in the member list). */
  own(anchor: HTMLElement): void {
    const user = this.#ctx.me.user;
    const member = this.#ctx.members.find((m) => m.id === user.id) ?? {
      id: user.id,
      username: user.username,
      display_name: user.display_name,
      avatar_version: user.avatar_version,
      status: this.#reported(),
      status_text: user.status_text,
      role_ids: [],
      bot: user.bot,
      voice: null,
    };
    void this.show(member, anchor, "right", "me");
  }
}
