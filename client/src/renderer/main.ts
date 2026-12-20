// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import "./design/fonts.css";
import "./design/tokens.css";
import "./design/components.css";
import "./app.css";

import { mount } from "svelte";

import App from "./App.svelte";
import { guestEntry, watchGuestLinks } from "./lib/guest";
import { settings } from "./lib/settings.svelte";

const target = document.getElementById("app");
if (!target) throw new Error("#app missing");

// Load settings (language) before mount.
await settings.load();
// A guest link (#170): the guest view instead of the app, without sign-in.
const guest = guestEntry();
watchGuestLinks();
if (guest) {
  const { default: GuestApp } = await import("./components/GuestApp.svelte");
  mount(GuestApp, { target, props: { entry: guest } });
} else {
  mount(App, { target });
}

// Xbox: controller instead of mouse and keyboard.
if (window.palaver.onGamepad) {
  const { startGamepad } = await import("./lib/gamepad");
  startGamepad();
}
