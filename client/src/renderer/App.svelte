<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { onMount } from "svelte";

  import type { StoredSession } from "../shared/bridge";
  import JoinLinkConfirm from "./components/JoinLinkConfirm.svelte";
  import LocalNetworkPrompt from "./components/LocalNetworkPrompt.svelte";
  import Login from "./components/Login.svelte";
  import Main from "./components/Main.svelte";
  import ServerRail from "./components/ServerRail.svelte";
  import TextMenu from "./components/TextMenu.svelte";
  import Unlock from "./components/Unlock.svelte";
  import type { SignedIn } from "./lib/account";
  import { Api, ApiError, hostOf, type Me, type User } from "./lib/api";
  import { type JoinCode, parseJoinCode } from "./lib/device-link";
  import { fromBase64, type Identity, identityFromPkcs8, toBase64 } from "./lib/e2ee";
  import { t } from "./lib/i18n.svelte";
  import { closeKeyring, openKeyring } from "./lib/keyring.svelte";
  import { localNetwork } from "./lib/local-network.svelte";
  import { faceOf, forgetFace, keepFace } from "./lib/server-faces";
  import { runBeforeQuit } from "./lib/quit";
  import { calls, ServerLink } from "./lib/servers.svelte";
  import { settings } from "./lib/settings.svelte";
  import * as shortcut from "./lib/shortcuts";
  import { files } from "./lib/attachments";
  import { avatars } from "./lib/avatar.svelte";
  import { sounds } from "./lib/sounds.svelte";
  import { trayState } from "./lib/tray";
  import { appWindow } from "./lib/windowshape";

  // Several servers at once (#135): one connection per stored sign-in, each with its own Main, only one shown.

  /** unlock: signed in, key not on this device yet; out: signed out, the server stays in the rail. */
  type State = { kind: "unlock"; me: Me } | { kind: "main"; me: Me } | { kind: "out" };

  interface Connection {
    link: ServerLink;
    api: Api;
    token: string;
    state: State;
  }

  /** Signed-in servers in rail order. */
  let connections = $state<Connection[]>([]);
  /** The shown server. */
  let active = $state("");
  /** Sessions read; until then the loading text. */
  let ready = $state(false);
  /** The sign-in for another server is open (the rail's "+"). */
  let adding = $state(false);
  /** The server the sign-in starts with. */
  let loginServer = $state("");
  /** A sign-in code that came as a link (Android), waiting for the user's yes. */
  let joinCode = $state<JoinCode | null>(null);

  const shown = $derived(connections.find((c) => c.link.server === active) ?? null);
  const links = $derived(connections.map((c) => c.link));
  /** The web client stays with the server it came from: no rail. */
  const fixedServer = window.palaver.server;

  /** Stored sign-ins, one per server, in rail order. */
  let sessions: StoredSession[] = [];
  /** Saves run one after another, so the last list wins. */
  let saving = Promise.resolve();

  /** Saves the session list in the background. */
  function persist(): void {
    const list = [...sessions];
    saving = saving
      .then(() => window.palaver.saveSessions(list))
      .catch((err: unknown) => {
        console.error("save sessions", err);
      });
  }

  /** Stores a server's sign-in: replaces it in place, or appends a new server. */
  function store(api: Api, token: string, identity: Identity | null): void {
    const session = { server: api.server, token, identity: identity ? toBase64(identity.pkcs8) : null };
    const i = sessions.findIndex((s) => s.server === api.server);
    sessions = i < 0 ? [...sessions, session] : sessions.with(i, session);
    persist();
  }

  /** Drops a server's sign-in. */
  function forget(server: string): void {
    sessions = sessions.filter((s) => s.server !== server);
    persist();
  }

  const lastShownKey = "palaver.shown-server";

  /** Shows a server; remembered on this device. */
  function show(server: string): void {
    active = server;
    adding = false;
    try {
      localStorage.setItem(lastShownKey, server);
    } catch {
      // Without storage: the first server next time.
    }
  }

  function lastShown(): string {
    try {
      return localStorage.getItem(lastShownKey) ?? "";
    } catch {
      return "";
    }
  }

  /** Adds or replaces a server's connection, keeping its place. */
  function put(c: Connection): void {
    const i = connections.findIndex((x) => x.link.server === c.link.server);
    const link = connections[i]?.link ?? c.link;
    link.locked = c.state.kind === "unlock";
    link.signedOut = c.state.kind === "out";
    if (i < 0) connections = [...connections, c];
    else connections[i] = { ...c, link };
  }

  /** A signed-out server's place in the rail, with the name and picture kept on this device. */
  function signedOut(server: string): Connection {
    const link = new ServerLink(server);
    const face = faceOf(server);
    if (face) {
      link.name = face.name;
      link.savedIcon = face.icon;
    }
    return { link, api: new Api(server), token: "", state: { kind: "out" } };
  }

  // Name and picture of every signed-in server, kept for when it is signed out.
  $effect(() => {
    for (const c of connections) {
      if (c.state.kind !== "main" || !c.link.name) continue;
      const version = c.link.iconVersion;
      void keepFace(c.link.server, c.link.name, version, avatars.serverIcon(c.api, version));
    }
  });

  async function enter(api: Api, token: string, identity: Identity | null): Promise<void> {
    const me = await api.me();
    if (identity) openKeyring(api, identity, me.user.id);
    put({ link: new ServerLink(api.server), api, token, state: identity ? { kind: "main", me } : { kind: "unlock", me } });
  }

  // Tray icon (desktop): the shown server's status, unread anywhere, the one call.
  $effect(() => {
    const setTray = window.palaver.setTray;
    if (!setTray) return;
    const on = shown?.state.kind === "main" ? shown.link : null;
    const holder = calls.holder;
    const c = holder?.voice.channel ?? null;
    void setTray(
      trayState(
        on
          ? { status: settings.current.status, presence: on.presence, unread: links.some((l) => l.alerts > 0) }
          : null,
        holder && c && !holder.voice.connecting
          ? { channel: c.name, micOn: holder.voice.micOn, deafened: holder.voice.deafened, canSpeak: holder.canSpeak() }
          : null,
      ),
    );
  });

  // Window title: the shown server's name; several servers are connected, only this one is on screen.
  $effect(() => {
    const name = !adding && shown?.state.kind === "main" ? shown.link.name : "";
    document.title = name && name !== "Palaver" ? `${name} – Palaver` : "Palaver";
  });

  // Desktop: app window size once a server is shown.
  const signedIn = $derived(!adding && shown?.state.kind === "main");
  $effect(() => {
    if (signedIn) appWindow();
  });

  // Android: palaver-join: links from the camera app; the start link once, later ones as they come.
  onMount(() => {
    const take = (link: string | null): void => {
      if (link) joinCode = parseJoinCode(link);
    };
    void window.palaver.takeJoinLink?.().then(take);
    return window.palaver.onJoinLink?.(take);
  });

  // Quitting (desktop): goodbye sound, then runBeforeQuit (lib/quit.ts).
  onMount(() =>
    window.palaver.onQuitting?.(async () => {
      await sounds.playToEnd("terminated");
      await runBeforeQuit();
    }),
  );

  onMount(async () => {
    sessions = await window.palaver.loadSessions();
    // All servers at once; one that fails stays out until the next start.
    await Promise.all(sessions.map((s) => resume(s)));
    const order = sessions.map((s) => s.server);
    connections = [...connections].sort((a, b) => order.indexOf(a.link.server) - order.indexOf(b.link.server));
    const last = lastShown();
    // A server that still waits for its unlock only starts shown when there is no other.
    const first =
      connections.find((c) => c.link.server === last && c.state.kind === "main") ??
      connections.find((c) => c.state.kind === "main") ??
      connections[0];
    if (first) active = first.link.server;
    else loginServer = sessions[0]?.server ?? "";
    ready = true;
  });

  /** Connects a stored sign-in; a signed-out server only takes its place in the rail. */
  async function resume(stored: StoredSession): Promise<void> {
    if (!stored.token) {
      put(signedOut(stored.server));
      return;
    }
    const api = new Api(stored.server, stored.token);
    try {
      await localNetwork.ensure([hostOf(stored.server)]);
      const identity = stored.identity ? await identityFromPkcs8(fromBase64(stored.identity)) : null;
      await enter(api, stored.token, identity);
    } catch (err) {
      // 401: signed out; other errors keep the sign-in.
      if (err instanceof ApiError && err.status === 401) signOff(stored.server);
      console.warn("resume", stored.server, err);
    }
  }

  async function loggedIn(session: SignedIn): Promise<void> {
    store(session.api, session.token, session.identity);
    await enter(session.api, session.token, session.identity);
    show(session.api.server);
  }
  /** Keys unlocked on this device. */
  async function keysReady(c: Connection, identity: Identity): Promise<void> {
    store(c.api, c.token, identity);
    await enter(c.api, c.token, identity);
  }

  function update(server: string, change: (me: Me) => Me): void {
    const c = connections.find((x) => x.link.server === server);
    if (c?.state.kind === "main") c.state = { kind: "main", me: change(c.state.me) };
  }

  /** Keeps a server in the rail without its sign-in; the web client has no rail and forgets it. */
  function signOff(server: string): void {
    if (fixedServer) {
      remove(server);
      return;
    }
    const i = sessions.findIndex((s) => s.server === server);
    if (i >= 0) sessions = sessions.with(i, { server, token: "", identity: null });
    persist();
    const link = connections.find((c) => c.link.server === server)?.link;
    if (link) {
      link.unread = 0;
      link.alerts = 0;
    }
    put(signedOut(server));
  }

  /** Signed out of one server: it stays in the rail, a shown one shows its sign-in. */
  async function loggedOut(server: string): Promise<void> {
    if (active === server) sounds.clear();
    files.forget(server);
    closeKeyring(server);
    calls.release(server);
    signOff(server);
    await Promise.resolve();
  }

  /** Takes a server out of the rail (its menu, signed out only): the next one shows, else the sign-in. */
  function remove(server: string): void {
    forget(server);
    forgetFace(server);
    connections = connections.filter((c) => c.link.server !== server);
    if (active !== server) return;
    const next = connections.find((c) => c.state.kind === "main") ?? connections[0];
    if (next) show(next.link.server);
    else {
      active = "";
      loginServer = fixedServer ? server : "";
    }
  }

  /** Sign-out from the unlock screen. */
  function leave(c: Connection): void {
    c.api
      .logout()
      .catch((err: unknown) => {
        console.warn("logout", err);
      })
      .finally(() => void loggedOut(c.api.server));
  }

  /** The rail's new order: shown at once, then stored. */
  function reorder(order: string[]): void {
    connections = [...connections].sort((a, b) => order.indexOf(a.link.server) - order.indexOf(b.link.server));
    sessions = [...sessions].sort((a, b) => order.indexOf(a.server) - order.indexOf(b.server));
    persist();
  }

  // Ctrl/Cmd+Shift+L: toggles light/dark.
  function onKey(e: KeyboardEvent): void {
    if (shortcut.matches(e, "L")) {
      e.preventDefault();
      void settings.toggleTheme();
    }
  }
</script>

<svelte:window onkeydown={onKey} />

{#snippet rail(embedded: boolean)}
  <ServerRail
    servers={links}
    {active}
    {embedded}
    onSelect={show}
    onAdd={() => {
      loginServer = "";
      adding = true;
    }}
    onReorder={reorder}
    onRemove={remove}
  />
{/snippet}

{#if !ready}
  <p class="loading">{t("app.loading")}</p>
{:else}
  {#each connections as c (c.link.server)}
    {#if c.state.kind === "main"}
      <Main
        api={c.api}
        me={c.state.me}
        link={c.link}
        active={!adding && c.link.server === active}
        onActivate={() => {
          show(c.link.server);
        }}
        rail={fixedServer ? undefined : rail}
        onLoggedOut={loggedOut}
        onUserChanged={(user: User) => {
          update(c.link.server, (me) => ({ ...me, user }));
        }}
        onMeChanged={(me: Me) => {
          update(c.link.server, () => me);
        }}
      />
    {/if}
  {/each}
  {#if adding || !shown}
    <Login
      server={loginServer}
      onLoggedIn={loggedIn}
      onCancel={adding && shown
        ? () => {
            adding = false;
          }
        : undefined}
    />
  {:else if shown.state.kind === "out"}
    {@const other = connections.find((x) => x.state.kind === "main")}
    {#key shown.link.server}
      <Login
        server={shown.link.server}
        onLoggedIn={loggedIn}
        onCancel={other
          ? () => {
              show(other.link.server);
            }
          : undefined}
      />
    {/key}
  {:else if shown.state.kind === "unlock"}
    {@const c = shown}
    {@const other = connections.find((x) => x.state.kind === "main")}
    <Unlock
      api={c.api}
      me={shown.state.me}
      onCancel={other
        ? () => {
            show(other.link.server);
          }
        : undefined}
      onDone={(identity: Identity) => keysReady(c, identity)}
      onLogout={() => {
        leave(c);
      }}
    />
  {/if}
  {#if joinCode}
    <JoinLinkConfirm
      code={joinCode}
      onDone={loggedIn}
      onClose={() => {
        joinCode = null;
      }}
    />
  {/if}
{/if}

{#if localNetwork.prompt}
  <LocalNetworkPrompt answer={localNetwork.prompt} />
{/if}

<TextMenu />

<style>
  .loading {
    margin: 0;
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--fg-muted);
  }
</style>
