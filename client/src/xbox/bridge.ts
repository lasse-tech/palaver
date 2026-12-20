// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// `window.palaver` on Xbox: the web bridge (session in IndexedDB, scrypt in a worker) inside the UWP shell's WebView2
// (xbox/MainPage.xaml.cs), but for any server and with the controller. The console shares no screen; the send UI
// hides itself on canShareScreen/canShareAudio/canUseCamera false.

import type { GamepadAction } from "../shared/bridge";
import { install as installWeb } from "../web/bridge";

/**
 * Controller buttons as the console sends them to the focused WebView: keydown with the Windows virtual-key codes
 * (VirtualKey.Gamepad*), with key repeat while held. Microsoft's Xbox WebView2 sample reads the same codes
 * (Media-App-Samples-for-XBOX, directionalnavigation-1.0.0.0.js); the Gamepad API itself does not work in WebView2
 * (WebView2Feedback#4366).
 */
const gamepadKeys = new Map<number, GamepadAction>([
  [203, "up"], // GamepadDPadUp
  [211, "up"], // GamepadLeftThumbstickUp
  [204, "down"], // GamepadDPadDown
  [212, "down"], // GamepadLeftThumbstickDown
  [205, "left"], // GamepadDPadLeft
  [214, "left"], // GamepadLeftThumbstickLeft
  [206, "right"], // GamepadDPadRight
  [213, "right"], // GamepadLeftThumbstickRight
  [195, "accept"], // GamepadA
  [196, "back"], // GamepadB
  [207, "menu"], // GamepadMenu
  [200, "pageUp"], // GamepadLeftShoulder
  [199, "pageDown"], // GamepadRightShoulder
  [197, "stage"], // GamepadX
  [208, "nav"], // GamepadView
]);

/** Start-up values from the shell (MainPage.DeviceScript), set before the page's scripts run. */
interface XboxConfig {
  /** Console model, e.g. "Xbox Series X"; "Xbox" if the system names none. */
  model: string;
  /** OS version, e.g. "10.0.26100.9438". */
  osVersion: string;
  arch: string;
}

declare global {
  var palaverXbox: XboxConfig | undefined;
}

export function install(): void {
  installWeb();
  const bridge = window.palaver;
  // The page comes from the app package, not from a server: the login asks for one.
  delete bridge.server;
  delete bridge.os;
  const config = globalThis.palaverXbox;
  bridge.osLabel = config?.model ?? "Xbox";
  bridge.osVersion = config?.osVersion ?? "";
  bridge.arch = config?.arch ?? "";
  bridge.canShareScreen = false;
  bridge.canShareAudio = false;
  bridge.canUseCamera = false;

  const handlers = new Set<(action: GamepadAction) => void>();
  window.addEventListener(
    "keydown",
    (e) => {
      // Instead of the deprecated keyCode: KeyboardEvent.key or .code. Not possible here: the console
      // sends controller buttons as keydown with VirtualKey codes 195-218, which have no standard key
      // or code value in WebView2, so keyCode is the only field that tells them apart.
      // eslint-disable-next-line @typescript-eslint/no-deprecated -- gamepad buttons have no standard key/code value
      const action = gamepadKeys.get(e.keyCode);
      if (!action) return;
      e.preventDefault();
      e.stopImmediatePropagation();
      for (const h of handlers) h(action);
    },
    true,
  );
  bridge.onGamepad = (handler) => {
    handlers.add(handler);
    return () => handlers.delete(handler);
  };

  // TV: overscan insets and controller focus rings (app.css).
  document.documentElement.dataset.tv = "";
}
