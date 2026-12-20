// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Wayland push-to-talk via the XDG GlobalShortcuts portal; keyboard keys only, one shortcut id per key.

import { randomBytes } from "node:crypto";

import { Bus, type Signal, type Variant } from "./dbus";

const PORTAL = "org.freedesktop.portal.Desktop";
const OBJECT = "/org/freedesktop/portal/desktop";
const SHORTCUTS = "org.freedesktop.portal.GlobalShortcuts";
/** Desktop file name (host app id). */
const APP_ID = "palaver";

/** KeyboardEvent.code → XKB keysym name, where the two differ. */
const keysyms: Record<string, string> = {
  Space: "space",
  Tab: "Tab",
  CapsLock: "Caps_Lock",
  Backquote: "grave",
  Minus: "minus",
  Equal: "equal",
  BracketLeft: "bracketleft",
  BracketRight: "bracketright",
  Backslash: "backslash",
  IntlBackslash: "less",
  Semicolon: "semicolon",
  Quote: "apostrophe",
  Comma: "comma",
  Period: "period",
  Slash: "slash",
  Insert: "Insert",
  Delete: "Delete",
  Home: "Home",
  End: "End",
  PageUp: "Prior",
  PageDown: "Next",
  Pause: "Pause",
  ScrollLock: "Scroll_Lock",
  ArrowUp: "Up",
  ArrowDown: "Down",
  ArrowLeft: "Left",
  ArrowRight: "Right",
  NumpadAdd: "KP_Add",
  NumpadSubtract: "KP_Subtract",
  NumpadMultiply: "KP_Multiply",
  NumpadDivide: "KP_Divide",
  NumpadDecimal: "KP_Decimal",
  NumpadEnter: "KP_Enter",
  ControlLeft: "Control_L",
  ControlRight: "Control_R",
  ShiftLeft: "Shift_L",
  ShiftRight: "Shift_R",
  AltLeft: "Alt_L",
  AltRight: "Alt_R",
  MetaLeft: "Super_L",
  MetaRight: "Super_R",
};

/** XKB keysym trigger for a KeyboardEvent.code. */
function trigger(code: string): string | undefined {
  if (code in keysyms) return keysyms[code];
  const letter = /^Key([A-Z])$/.exec(code);
  if (letter?.[1]) return letter[1].toLowerCase();
  const digit = /^(?:Digit|Numpad)(\d)$/.exec(code);
  if (digit?.[1]) return code.startsWith("Numpad") ? `KP_${digit[1]}` : digit[1];
  if (/^F\d{1,2}$/.test(code)) return code;
  return undefined;
}

const str = (value: string): Variant => ({ sig: "s", value });
const token = (): string => `palaver${randomBytes(6).toString("hex")}`;

let bus: Bus | null = null;
let connecting: Promise<Bus> | null = null;
/** Open session handle and shortcut id. */
let session: { handle: string; id: string } | null = null;
let notify: (down: boolean) => void = () => undefined;
let held = false;
/** Request object path → Response waiter. */
const requests = new Map<string, (code: number, results: Record<string, unknown>) => void>();
/** Unique name that owns PORTAL now; only its signals count (AddMatch sender rules do not stop direct sends). */
let portalOwner = "";

function press(down: boolean): void {
  if (down === held) return;
  held = down;
  notify(down);
}

function onSignal(s: Signal): void {
  if (s.sender === "org.freedesktop.DBus" && s.iface === "org.freedesktop.DBus" && s.member === "NameOwnerChanged") {
    const owner = s.body[2];
    if (s.body[0] === PORTAL) portalOwner = typeof owner === "string" ? owner : "";
    return;
  }
  if (!portalOwner || s.sender !== portalOwner) return;
  if (s.iface === "org.freedesktop.portal.Request" && s.member === "Response") {
    const waiter = requests.get(s.path);
    requests.delete(s.path);
    waiter?.(Number(s.body[0]), (s.body[1] ?? {}) as Record<string, unknown>);
    return;
  }
  if (s.iface !== SHORTCUTS || (s.member !== "Activated" && s.member !== "Deactivated")) return;
  const [handle, id] = s.body;
  if (session && handle === session.handle && id === session.id) press(s.member === "Activated");
}

/** Portal connection, opened once and registered under APP_ID. */
function connect(): Promise<Bus> {
  if (bus && !bus.closed) return Promise.resolve(bus);
  connecting ??= (async () => {
    const b = await Bus.connect();
    b.onSignal(onSignal);
    b.onClose(() => {
      if (bus === b) bus = null;
      portalOwner = "";
      session = null;
      for (const waiter of requests.values()) waiter(2, {});
      requests.clear();
      press(false);
    });
    // Host app registry (portal 1.19+).
    await b
      .call({
        destination: PORTAL,
        path: OBJECT,
        iface: "org.freedesktop.host.portal.Registry",
        member: "Register",
        signature: "sa{sv}",
        body: [APP_ID, {}],
      })
      .catch(() => undefined);
    await b.addMatch(
      `type='signal',sender='org.freedesktop.DBus',interface='org.freedesktop.DBus',member='NameOwnerChanged',arg0='${PORTAL}'`,
    );
    const [owner] = await b.call({
      destination: "org.freedesktop.DBus",
      path: "/org/freedesktop/DBus",
      iface: "org.freedesktop.DBus",
      member: "GetNameOwner",
      signature: "s",
      body: [PORTAL],
    });
    portalOwner = String(owner);
    await b.addMatch(`type='signal',sender='${PORTAL}',interface='org.freedesktop.portal.Request',member='Response'`);
    await b.addMatch(`type='signal',sender='${PORTAL}',interface='${SHORTCUTS}'`);
    bus = b;
    return b;
  })().finally(() => {
    connecting = null;
  });
  return connecting;
}

/** Calls a Request-based portal method and awaits its Response; optionsAt: index of the options arg. */
async function request(
  b: Bus,
  member: string,
  signature: string,
  body: unknown[],
  optionsAt: number,
): Promise<{ code: number; results: Record<string, unknown> }> {
  const handleToken = token();
  const sender = b.name.slice(1).replace(/\./g, "_");
  const expected = `${OBJECT}/request/${sender}/${handleToken}`;
  const answer = new Promise<{ code: number; results: Record<string, unknown> }>((resolve) => {
    requests.set(expected, (code, results) => {
      resolve({ code, results });
    });
  });
  const options = { ...(body[optionsAt] as Record<string, Variant>), handle_token: str(handleToken) };
  const args = body.map((v, i) => (i === optionsAt ? options : v));
  try {
    const [handle] = await b.call({ destination: PORTAL, path: OBJECT, iface: SHORTCUTS, member, signature, body: args });
    // Request path chosen by the portal (< 0.9).
    if (handle !== expected) {
      const waiter = requests.get(expected);
      requests.delete(expected);
      if (waiter) requests.set(String(handle), waiter);
    }
  } catch (err) {
    requests.delete(expected);
    throw err;
  }
  return answer;
}

/** Closes the portal session. */
async function closeSession(): Promise<void> {
  const s = session;
  session = null;
  press(false);
  if (!s || !bus || bus.closed) return;
  await bus
    .call({ destination: PORTAL, path: s.handle, iface: "org.freedesktop.portal.Session", member: "Close" })
    .catch(() => undefined);
}

let generation = 0;

/** Binds the push-to-talk key (null: unbind); true once bound, false if unavailable or declined. */
export async function bindPortalPtt(
  code: string | null,
  description: string,
  onChange: (down: boolean) => void,
): Promise<boolean> {
  const mine = ++generation;
  notify = onChange;
  await closeSession();
  if (code === null) return false;
  try {
    const b = await connect();
    const created = await request(
      b,
      "CreateSession",
      "a{sv}",
      [{ session_handle_token: str(token()) }],
      0,
    );
    const handle = created.results.session_handle;
    if (created.code !== 0 || typeof handle !== "string") return false;
    const id = `push-to-talk-${code}`;
    const preferred = trigger(code);
    const shortcut: Record<string, Variant> = { description: str(description) };
    if (preferred) shortcut.preferred_trigger = str(preferred);
    const bound = await request(b, "BindShortcuts", "oa(sa{sv})sa{sv}", [handle, [[id, shortcut]], "", {}], 3);
    const list = (bound.results.shortcuts ?? []) as [string, Record<string, unknown>][];
    session = { handle, id };
    // Superseded by a newer call.
    if (mine !== generation) {
      await closeSession();
      return false;
    }
    if (bound.code !== 0 || !list.some(([bid]) => bid === id)) {
      await closeSession();
      return false;
    }
    return true;
  } catch (err) {
    console.warn("push-to-talk portal", err);
    return false;
  }
}

/** Unbinds and closes the portal connection. */
export function stopPortalPtt(): void {
  generation++;
  session = null;
  held = false;
  bus?.close();
  bus = null;
}
