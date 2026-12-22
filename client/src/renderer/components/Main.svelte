<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { onDestroy, onMount, type Snippet, untrack } from "svelte";
  import { SvelteMap } from "svelte/reactivity";

  import { layoutLimits } from "../../shared/bridge";
  import { AfkWatch } from "../lib/afk.svelte";
  import type { Api, Channel, ChannelKind, Guest, Me, Member, Permission, User } from "../lib/api";
  import { ApiError, hostOf, shownTitle } from "../lib/api";
  import { avatars } from "../lib/avatar.svelte";
  import { onBack } from "../lib/back";
  import { trackCallStatus } from "../lib/call-status.svelte";
  import { insertIntoComposer } from "../lib/composer.svelte";
  import type { ChannelDialog } from "../lib/dialogs";
  import { askedLater } from "../lib/dogan";
  import { EventStream, type ServerEvent } from "../lib/events.svelte";
  import type { HeaderTemplate } from "../lib/header";
  import { Heartbeat } from "../lib/heartbeat.svelte";
  import { t } from "../lib/i18n.svelte";
  import { keySharing, shareKeys } from "../lib/key-share.svelte";
  import { saveLayout } from "../lib/layout";
  import { localNetwork } from "../lib/local-network.svelte";
  import type { MainContext } from "../lib/main-context";
  import { errorText } from "../lib/messages";
  import { MinutesSession } from "../lib/minutes-session.svelte";
  import { DirectCalls } from "../lib/direct-calls.svelte";
  import { Notifier } from "../lib/notifier.svelte";
  import { paneSwipe } from "../lib/pane-swipe";
  import { type Pane, Panes } from "../lib/panes.svelte";
  import { listenPlatform } from "../lib/platform-actions";
  import { Profiles } from "../lib/profiles.svelte";
  import { currentStatus } from "../lib/presence";
  import { beforeQuit } from "../lib/quit";
  import { ScreenShare } from "../lib/screen-share.svelte";
  import { ServerFacts } from "../lib/server-facts.svelte";
  import { type CallHolder, calls, type ServerLink } from "../lib/servers.svelte";
  import type { AudioChoice } from "../lib/share";
  import { keepSelfRead, selfReadOf } from "../lib/self-read";
  import { type SettingsArea, settings } from "../lib/settings.svelte";
  import * as shortcut from "../lib/shortcuts";
  import { sounds } from "../lib/sounds.svelte";
  import { guestPrefix, Voice, type VoiceMember } from "../lib/voice.svelte";
  import About from "./About.svelte";
  import ChannelDialogs from "./ChannelDialogs.svelte";
  import ChannelList from "./ChannelList.svelte";
  import ChannelMenu from "./ChannelMenu.svelte";
  import ChannelSettingsDialog from "./ChannelSettingsDialog.svelte";
  import DirectPicker from "./DirectPicker.svelte";
  import DoganConsent from "./DoganConsent.svelte";
  import InviteDialog from "./InviteDialog.svelte";
  import MainBanners from "./MainBanners.svelte";
  import MemberDialog from "./MemberDialog.svelte";
  import MemberList from "./MemberList.svelte";
  import GuestMenu from "./GuestMenu.svelte";
  import MemberMenu from "./MemberMenu.svelte";
  import MembersToggle from "./MembersToggle.svelte";
  import MinutesDialogs from "./MinutesDialogs.svelte";
  import MobileBar from "./MobileBar.svelte";
  import PendingDialog from "./PendingDialog.svelte";
  import PhoneCodeDialog from "./PhoneCodeDialog.svelte";
  import ProfileCard from "./ProfileCard.svelte";
  import LinkDeviceDialog from "./LinkDeviceDialog.svelte";
  import RolesDialog from "./RolesDialog.svelte";
  import ScreenPicker from "./ScreenPicker.svelte";
  import ShareSheet from "./ShareSheet.svelte";
  import SidebarRail from "./SidebarRail.svelte";
  import SignOutConfirm from "./SignOutConfirm.svelte";
  import TextChannel from "./TextChannel.svelte";
  import UserPanel from "./UserPanel.svelte";
  import DirectCallButtons from "./DirectCallButtons.svelte";
  import IconButton from "./ui/IconButton.svelte";
  import IncomingCall from "./IncomingCall.svelte";
  import VoiceCall from "./VoiceCall.svelte";
  import VoiceCallPanel from "./VoiceCallPanel.svelte";
  import type { Participant } from "./ui/ChannelItem.svelte";
  import ServerHead from "./ui/ServerHead.svelte";
  import Splitter from "./ui/Splitter.svelte";

  interface Props {
    api: Api;
    me: Me;
    onLoggedOut: (server: string) => Promise<void>;
    onUserChanged: (user: User) => void;
    /** Account and permissions changed (e.g. let in by an admin). */
    onMeChanged: (me: Me) => void;
    /** What the rail and the tray show of this server. */
    link: ServerLink;
    /** Shown; the others stay connected in the background (#135). */
    active: boolean;
    /** Asks the app to show this server. */
    onActivate: () => void;
    /** The server rail, left of the channel list. */
    rail?: Snippet<[boolean]> | undefined;
  }

  let { api, me: account, onLoggedOut, onUserChanged, onMeChanged, link, active, onActivate, rail }: Props = $props();

  /** Admin outside the administration mode: the app as a member sees it; the server still grants the real rights. */
  const memberView = $derived(account.member_permissions !== undefined && !settings.current.adminMode);
  /** The account as shown: member permissions in the member view. */
  const me = $derived<Me>(memberView ? { ...account, permissions: account.member_permissions ?? [] } : account);
  /** Admin by the real rights: waiting accounts are reported in the member view too. */
  const isAdmin = $derived(account.permissions.includes("admin"));

  /** Waiting states, polled without push. */
  const pollMs = 30_000;
  /** Members and channels, polled without push. */
  const membersPollMs = 10_000;
  /** Members and channels with push: safety net. */
  const pushedPollMs = 60_000;

  const can = (p: Permission): boolean => me.permissions.includes(p);
  const canIn = (c: Channel, p: Permission): boolean => (c.permissions ?? me.permissions).includes(p);

  const voice = new Voice();
  /** Server push (#7): one stream per Api, kept while App replaces its view of the same Api. */
  let streamOf: { api: Api; stream: EventStream } | null = null;
  const events = $derived.by(() => {
    if (streamOf?.api !== api) streamOf = { api, stream: new EventStream(api) };
    return streamOf.stream;
  });

  $effect(() => {
    const stream = events;
    const off = stream.on(onEvent);
    stream.start();
    return () => {
      off();
      stream.stop();
    };
  });

  let channels = $state<Channel[]>([]);
  /** Every channel the account can see, also in the member view (keys are handed out for all of them). */
  let realChannels = $state<Channel[]>([]);
  let members = $state<Member[]>([]);
  /** Guests in visible voice channels (#170). */
  let guests = $state<Guest[]>([]);
  let selectedText = $state<Channel | null>(null);
  let error = $state("");
  /** The banner's error came from the network: cleared once the event socket is back. */
  let networkError = false;
  let dialog = $state<
    "about" | "settings" | "invite" | "link" | "phone" | "pending" | "roles" | "direct" | "dogan" | null
  >(null);
  /** The settings area to open with. */
  let settingsTab = $state<SettingsArea>("general");
  /** Narrow: the settings open straight in settingsTab (from the profile card). */
  let settingsDetail = $state(false);
  /** The channel whose settings are open. */
  let settingsFor = $state<Channel | null>(null);
  let channelDialog = $state<ChannelDialog | null>(null);
  let channelMenu = $state<{ channel: Channel; x: number; y: number } | null>(null);
  let memberMenu = $state<{ member: Member; x: number; y: number } | null>(null);
  let guestMenu = $state<{ guest: Guest; x: number; y: number } | null>(null);
  /** The member dialog's member. */
  let memberFor = $state<Member | null>(null);
  /** The stage's expanded screen (identity); null: all as previews. */
  let expandedScreen = $state<string | null>(null);
  let pendingCount = $state(0);
  /** Admin alone on the server in the member view (#111). */
  const aloneAsMember = $derived(memberView && members.length === 1 && members[0]?.id === me.user.id);
  /** Muted by a moderator. */
  const serverMuted = $derived(members.find((m) => m.id === me.user.id)?.voice?.server_muted ?? false);
  /** Just let in by an admin. */
  let welcome = $state(false);
  /** A tapped notification's channel, opened once the channels are loaded. */
  let openChannelId: number | null = null;
  /** A message to scroll to in the text channel being opened. */
  let focusTarget = $state<{ channel: number; message: number } | null>(null);
  let confirmSignOut = $state(false);
  /** A newer build was installed (desktop). */
  let updateInstalled = $state(false);

  const panes = new Panes();
  const navigate = panes.navigate;
  const phone = $derived(panes.phone.current);

  /** In a call: the stage, or a text channel clicked meanwhile. */
  let showStage = $state(true);
  const stageShown = $derived(voice.channel !== null && showStage);
  /** Phones: the voice chat in the tiles' place (not kept). */
  let phoneChatOpen = $state(false);
  /** The voice chat beside the stage; desktop: kept in the settings. */
  const chatOpen = $derived(phone ? phoneChatOpen : !settings.current.layout.voiceChatHidden);
  /** Anchor of the minutes' template menu in the phone's top bar. */
  let minutesAnchor = $state<HTMLElement>();

  function setChatOpen(open: boolean): void {
    if (phone) phoneChatOpen = open;
    else saveLayout({ voiceChatHidden: !open });
  }

  /** The joined voice channel from the channel list; the same object while unchanged. */
  let voiceChat = $state<Channel | null>(null);
  $effect(() => {
    const id = voice.channel?.id;
    const fresh = channels.find((c) => c.id === id) ?? null;
    const open = untrack(() => voiceChat);
    if (
      fresh === null ||
      open?.id !== fresh.id ||
      fresh.name !== open.name ||
      String(fresh.permissions) !== String(open.permissions) ||
      fresh.motd_rev !== open.motd_rev
    ) {
      voiceChat = fresh;
    }
  });

  const ctx: MainContext = {
    get api() {
      return api;
    },
    get events() {
      return events;
    },
    get me() {
      return me;
    },
    get channels() {
      return channels;
    },
    get realChannels() {
      return realChannels;
    },
    get members() {
      return members;
    },
    get guests() {
      return guests;
    },
    can,
    canIn,
    run,
  };

  const minutes = new MinutesSession(ctx, () => voiceChat, () => voice.channel?.id);
  const afk = new AfkWatch(ctx, voice, joinVoice);
  const heartbeat = new Heartbeat(ctx, () => afk.awaySeconds(), loadMembers);
  const notifier = new Notifier(ctx, {
    looking,
    voiceId: () => voice.channel?.id,
    open: (c: Channel) => {
      onActivate();
      selectText(c);
    },
    openPending,
  });
  const directCalls = new DirectCalls(ctx, {
    voice,
    join: async (c: Channel, camera: boolean) => {
      await joinVoice(c);
      if (camera && voice.channel?.id === c.id && !voice.cameraOn && canCamera(c)) await run(() => voice.toggleCamera());
    },
    leave: leaveVoice,
    active: () => active,
    onRing: (call) => {
      const c = channels.find((x) => x.id === call.channel_id);
      const name = members.find((m) => m.id === call.caller_id)?.display_name ?? "";
      if (c) notifier.incomingCall(c, t("call.notify", { name }), call.video ? t("call.video") : t("call.voice"));
    },
  });
  /** The camera may be turned on in this channel's call. */
  const canCamera = (c: Channel): boolean => window.palaver.canUseCamera !== false && canIn(c, "camera");
  /** The open direct message can be called (1:1 call). */
  const dmCallActive = $derived(
    selectedText?.direct === true &&
      (selectedText.peer ?? null) !== null &&
      canIn(selectedText, "connect") &&
      voice.channel?.id !== selectedText.id,
  );
  const callPeer = (video: boolean): void => {
    const dm = selectedText;
    if (dm) void run(() => directCalls.start(dm, video));
  };
  // Answered, declined or left: the call follows; the ring sound starts.
  $effect(() => {
    directCalls.check();
    directCalls.ring();
  });
  const share = new ScreenShare(voice, run);
  const profiles = new Profiles(ctx, () => heartbeat.reported);
  const server = new ServerFacts();

  /** The user sees this channel's messages right now. */
  function looking(c: Channel): boolean {
    return (
      active &&
      document.hasFocus() &&
      ((selectedText?.id === c.id && !stageShown) || (stageShown && chatOpen && voiceChat?.id === c.id))
    );
  }

  // Back from the channel or member list returns to the channel.
  onMount(() =>
    onBack(() => {
      if (!active || !phone || panes.pane === "content") return false;
      navigate("content");
      return true;
    }),
  );

  const landing = $derived(channels.find((c) => c.landing) ?? null);

  /** A voice member's picture; the own one always current. */
  function avatarOf(m: VoiceMember): string | undefined {
    if (m.guest) return undefined;
    return avatars.url(api, Number(m.identity), m.isLocal ? me.user.avatar_version : m.avatarVersion);
  }

  const participants = $derived<Participant[]>(
    voice.members.map((m) => ({
      identity: m.identity,
      name: m.name,
      isLocal: m.isLocal,
      avatar: avatarOf(m),
      speaking: m.speaking,
      muted: !m.micOn,
      live: m.sharing,
      camera: m.cameraOn,
      guest: m.guest,
      title: m.guest ? undefined : shownTitle(members.find((x) => String(x.id) === m.identity) ?? {}),
    })),
  );
  async function run(action: () => Promise<void>): Promise<void> {
    error = "";
    networkError = false;
    try {
      await action();
    } catch (err) {
      console.error(err);
      error = errorText(err);
      networkError = err instanceof ApiError && err.code === "network";
    }
  }

  async function loadChannels(): Promise<void> {
    // Member view: only channels a member sees, with member permissions; DMs named after the peer.
    const asMember = memberView;
    const directName = (c: Channel): string =>
      !c.peer ? t("text.deleted") : c.peer.id === me.user.id ? t("direct.self", { name: c.peer.display_name }) : c.peer.display_name;
    const all = await api.channels();
    realChannels = all;
    channels = await withSelfRead(
      all
        .filter((c) => !asMember || (c.member_permissions ?? []).includes("view_channel"))
        .map((c) => (asMember ? { ...c, permissions: c.member_permissions ?? [] } : c))
        .map((c) => (c.direct ? { ...c, name: directName(c) } : c)),
    );
    void notifier.notifyNew();
    // The open channel follows changes (same object while unchanged); closes when no longer visible.
    if (selectedText) {
      const open = selectedText;
      const fresh = channels.find((c) => c.id === open.id);
      if (!fresh) selectedText = null;
      else if (
        fresh.name !== open.name ||
        String(fresh.permissions) !== String(open.permissions) ||
        fresh.motd_rev !== open.motd_rev
      ) {
        selectedText = fresh;
      }
    }
    if (openChannelId !== null) openChannel(openChannelId);
    // Else the last channel, else the landing channel.
    if (!selectedText) {
      const last = channels.find((c) => c.id === me.user.last_channel_id);
      selectedText = last ?? channels.find((c) => c.landing) ?? null;
    }
  }

  /** The direct message to oneself. */
  function isSelfDirect(c: Channel): boolean {
    return c.direct && c.peer?.id === me.user.id;
  }

  /** Unread count of the direct message to oneself, by newest message and this device's marker. */
  let selfUnread: { channel: number; last: number; read: number; count: number } | null = null;

  /** The direct message to oneself shows this device's read marker (lib/self-read.ts); new devices start read. */
  async function withSelfRead(list: Channel[]): Promise<Channel[]> {
    return Promise.all(
      list.map(async (c) => {
        if (!isSelfDirect(c)) return c;
        const last = c.last_message_id ?? 0;
        let read = selfReadOf(api.server, c.id);
        if (read === null) {
          read = last;
          keepSelfRead(api.server, c.id, last);
        }
        if (last <= read) return { ...c, last_read_id: read, unread_count: 0 };
        const cached = selfUnread;
        if (cached?.channel === c.id && cached.last === last && cached.read === read) {
          return { ...c, last_read_id: read, unread_count: cached.count };
        }
        // The server counts only others' messages; capped like it.
        const count = (await api.messages(c.id, { limit: 100 })).filter((m) => m.id > read && !m.deleted).length;
        selfUnread = { channel: c.id, last, read, count };
        return { ...c, last_read_id: read, unread_count: count };
      }),
    );
  }

  type Column = "nav" | "members" | "voiceChat";
  /** Column widths while dragged; saved on release. */
  const dragging = new SvelteMap<Column, number>();
  const width = (c: Column): number => dragging.get(c) ?? settings.current.layout[c];
  const navCollapsed = $derived(settings.current.layout.navCollapsed && !phone);
  /** Member list hidden by its toggle (desktop), separately for stage and text channels. */
  const membersHidden = $derived(
    (stageShown ? settings.current.layout.voiceMembersHidden : settings.current.layout.membersHidden) && !phone,
  );
  /** Phones open the member list from the top bar; pending accounts have none. */
  const showMembersToggle = $derived(!me.user.pending && !phone);
  /** The folded sidebar's width. */
  const railWidth = 56;
  /** The server rail's width (#135); folded, the sidebar's rail holds the servers. */
  const serverRailWidth = 72;

  function toggleMembers(): void {
    saveLayout(stageShown ? { voiceMembersHidden: !membersHidden } : { membersHidden: !membersHidden });
  }

  function commitWidth(c: Column, w: number): void {
    dragging.delete(c);
    saveLayout({ [c]: w });
  }

  /** Unread messages shown for a channel; 0: none (never the one open). */
  function unreadCount(c: Channel): number {
    const unread = (c.last_message_id ?? 0) > (c.last_read_id ?? 0) && !(selectedText?.id === c.id && !stageShown);
    return unread ? Math.max(1, c.unread_count ?? 1) : 0;
  }

  const railUnread = $derived(channels.reduce((n, c) => n + unreadCount(c), 0));

  /** Moves the read marker to the channel's newest message. */
  async function markChannelRead(c: Channel): Promise<void> {
    const last = c.last_message_id ?? 0;
    if (last === 0) return;
    await api.markRead(c.id, last);
    channelRead(c.id, last);
  }

  /** Records what the user has seen in a channel. */
  function channelRead(channelId: number, messageId: number): void {
    if (channels.some((c) => c.id === channelId && isSelfDirect(c))) keepSelfRead(api.server, channelId, messageId);
    channels = channels.map((c) =>
      c.id === channelId
        ? {
            ...c,
            last_read_id: Math.max(c.last_read_id ?? 0, messageId),
            // Read to the end: 0; else the next channel list counts.
            unread_count: messageId >= (c.last_message_id ?? 0) ? 0 : (c.unread_count ?? 1),
          }
        : c,
    );
  }

  /** Opens a tapped notification's text channel. */
  function openChannel(id: number): void {
    const c = channels.find((ch) => ch.id === id && ch.kind === "text");
    if (!c) {
      // Not loaded yet: loadChannels opens it.
      openChannelId = channels.length === 0 ? id : null;
      return;
    }
    openChannelId = null;
    selectText(c);
  }

  /** Opens a channel's chat at a message; false if the channel is not visible. */
  function openMessage(channelId: number, messageId: number): boolean {
    const c = channels.find((ch) => ch.id === channelId);
    if (!c) return false;
    focusTarget = { channel: c.id, message: messageId };
    selectText(c);
    return true;
  }

  /** Back to the call's stage. */
  function showCall(): void {
    navigate("content", () => (showStage = true));
  }

  /** A voice channel's chat: beside the stage for the own call, else like a text channel. */
  function openVoiceChat(c: Channel): void {
    if (voice.channel?.id === c.id) {
      showCall();
      setChatOpen(true);
      return;
    }
    selectText(c);
  }

  function selectText(c: Channel): void {
    navigate("content", () => {
      selectedText = c;
      showStage = false;
    });
    void window.palaver.clearNotification?.({ server: api.server, channel: c.id });
    api.setLastChannel(c.id).catch((err: unknown) => {
      console.warn("last channel", err);
    });
  }

  /** Opens the direct-message channel with a member, created on first use. */
  async function openDirect(userId: number): Promise<void> {
    dialog = null;
    profiles.open = null;
    memberMenu = null;
    await run(async () => {
      const c = await api.openDirect(userId);
      await loadChannels();
      const fresh = channels.find((ch) => ch.id === c.id);
      if (fresh) selectText(fresh);
    });
  }

  /** Opens the direct message with a member and rings them. */
  async function callMember(userId: number, video: boolean): Promise<void> {
    await openDirect(userId);
    // selectText sets selectedText after the view transition.
    const dm = channels.find((c) => c.direct && c.peer?.id === userId);
    if (dm) await run(() => directCalls.start(dm, video));
  }

  function openSettings(tab: SettingsArea, detail = false): void {
    settingsTab = tab;
    settingsDetail = detail;
    dialog = "settings";
  }

  /** Pending accounts: checks whether an admin let them in. */
  async function checkApproval(): Promise<void> {
    const fresh = await api.me();
    if (fresh.user.pending) return;
    welcome = true;
    onMeChanged(fresh);
    await loadChannels();
  }

  /** The own account changed (pushed). */
  async function refreshMe(): Promise<void> {
    if (me.user.pending) {
      await checkApproval();
      return;
    }
    onMeChanged(await api.me());
    await loadChannels();
  }

  // Server connection sounds: on connecting (also at start) and when an open connection breaks.
  let serverConnected: boolean | null = null;
  $effect(() => {
    const now = events.connected;
    if (now !== serverConnected && (now || serverConnected !== null) && untrack(() => active)) {
      sounds.play(now ? "server-connected" : "server-disconnected");
    }
    serverConnected = now;
  });

  $effect(() => {
    if (!events.connected) return;
    untrack(() => {
      if (networkError) error = "";
      networkError = false;
    });
  });

  /** Event sounds of the shown server: when it is shown and when an admin changes them. */
  function loadSounds(): void {
    if (!active) return;
    sounds.load(api).catch((err: unknown) => {
      console.warn("sounds", err);
    });
  }

  /** Runs task soon, once per burst of calls. */
  function coalesced(task: () => Promise<void>, label: string): () => void {
    let timer: ReturnType<typeof setTimeout> | undefined;
    return () => {
      if (timer !== undefined) return;
      timer = setTimeout(() => {
        timer = undefined;
        task().catch((err: unknown) => {
          console.warn(label, err);
        });
      }, 150);
    };
  }

  const channelsSoon = coalesced(() => loadChannels(), "channels");
  const membersSoon = coalesced(() => loadMembers(), "members");
  const pendingSoon = coalesced(() => checkPending(), "pending");
  const meSoon = coalesced(() => refreshMe(), "me");

  // Switching the administration mode reloads channels, members and the queue.
  let shownAsMember: boolean | null = null;
  $effect(() => {
    const asMember = memberView;
    untrack(() => {
      if (shownAsMember !== null && shownAsMember !== asMember) {
        channelsSoon();
        membersSoon();
      }
      shownAsMember = asMember;
    });
  });

  /** Server push; details come over REST. */
  function onEvent(e: ServerEvent): void {
    switch (e.type) {
      case "hello":
        // (Re)connected: catch up.
        void currentStatus(settings.current.status).then((status) => events.sendPresence(status));
        if (me.user.pending) meSoon();
        else {
          channelsSoon();
          membersSoon();
          if (isAdmin) pendingSoon();
        }
        server.load(api, afk);
        loadSounds();
        if (voice.channel) void minutes.load();
        if (!me.user.pending) void run(() => directCalls.refresh());
        break;
      case "call":
        void run(() => directCalls.refresh());
        break;
      case "sounds":
        loadSounds();
        break;
      case "voice_move": {
        const target = channels.find((c) => c.id === e.channel_id);
        if (target && voice.channel) afk.followMove(target);
        break;
      }
      case "voice_timeout":
        afk.notice = { kind: "timeout" };
        break;
      case "channels":
      case "messages":
        // Unread markers and notifications; the open channel fetches itself.
        channelsSoon();
        break;
      case "members":
        if (!me.user.pending) membersSoon();
        break;
      case "pending":
        if (isAdmin) pendingSoon();
        break;
      case "server":
        server.load(api, afk);
        break;
      case "me":
        meSoon();
        break;
      case "keys":
        if (e.channel_id === undefined && !me.user.pending) shareKeys(ctx);
        break;
      case "minutes":
        if (e.channel_id === voice.channel?.id) void minutes.load();
        break;
      case "error":
        console.warn("events", e.error);
        break;
    }
  }

  /** Admins: how many accounts wait; new ones are notified. */
  async function checkPending(): Promise<void> {
    const users = await api.pendingUsers();
    pendingCount = users.length;
    notifier.pendingAccounts(users);
  }

  /** The waiting accounts' queue, in the administration mode (notification tapped). */
  function openPending(): void {
    onActivate();
    if (!settings.current.adminMode) void settings.update({ adminMode: true });
    dialog = "pending";
  }

  // Polls waiting states while the server cannot push.
  $effect(() => {
    const poll = me.user.pending ? checkApproval : isAdmin ? checkPending : null;
    if (!poll || events.connected) return;
    const tick = (): void => {
      poll().catch((err: unknown) => {
        console.warn("poll", err);
      });
    };
    tick();
    const timer = setInterval(tick, pollMs);
    return () => {
      clearInterval(timer);
    };
  });

  onMount(() => {
    void run(loadChannels);
    server.load(api, afk);
  });

  // Shown: its sounds; the owner is asked about Dogan once while undecided.
  let doganAsked = false;
  $effect(() => {
    if (!active) return;
    untrack(() => {
      loadSounds();
      if (!doganAsked) {
        doganAsked = true;
        askDogan();
      }
    });
  });

  /** Asks the owner about Dogan while undecided (docs/dogan.md); "later" waits for the next start. */
  function askDogan(): void {
    if (!account.server_owner || askedLater(api.server)) return;
    api
      .dogan()
      .then((info) => {
        if (info.available && info.state === "undecided" && dialog === null) dialog = "dogan";
      })
      .catch((err: unknown) => {
        console.warn("dogan", err);
      });
  }

  onDestroy(() => {
    calls.release(api.server);
    void voice.leave();
  });

  /** This server's call for the other servers' views. */
  const holder: CallHolder = {
    get server() {
      return api.server;
    },
    voice,
    label: () => {
      const name = voice.channel?.name ?? "";
      return server.name ? `${name} · ${server.name}` : name;
    },
    canSpeak: () => voice.channel !== null && canIn(voice.channel, "speak") && !serverMuted,
    canHear: () => !afk.silent,
    // Not through run(): a failing leave must reach calls.claim, which then aborts the join.
    leave: () => voice.leave(),
    open: () => {
      onActivate();
      showCall();
    },
  };

  // The call ended here (left, kicked, disconnected): no longer the one call.
  let hadCall = false;
  $effect(() => {
    const inCall = voice.channel !== null;
    if (hadCall && !inCall) calls.release(api.server);
    hadCall = inCall;
  });

  /** A call on another server, shown in this server's sidebar. */
  const foreignCall = $derived(
    voice.channel === null && calls.holder !== null && calls.holder.server !== api.server ? calls.holder : null,
  );

  // Quitting (desktop) leaves the call quietly.
  onMount(() => beforeQuit(() => voice.leave(null)));

  /** Joins a voice channel; quiet: no join sound. */
  function joinVoice(c: Channel, quiet = false): Promise<void> {
    navigate("content", () => {
      showStage = true;
    });
    if (voice.channel?.id === c.id) return Promise.resolve();
    return run(async () => {
      // One call over all servers: the other server's call ends first.
      await calls.claim(holder);
      try {
        await voice.join(api, c, canIn(c, "speak") && !serverMuted, localNetworkFirst, quiet);
      } catch (err) {
        if (!voice.channel) calls.release(api.server);
        throw err;
      }
    }).then(refreshMembersSoon);
  }

  function leaveVoice(): Promise<void> {
    directCalls.hangUp();
    return run(() => voice.leave()).then(refreshMembersSoon);
  }

  /** After changes to roles, overrides or members: own permissions and the lists. */
  async function permissionsChanged(): Promise<void> {
    onMeChanged(await api.me());
    await Promise.all([loadChannels(), loadMembers()]);
  }

  /** The open view is a text channel the user can write to. */
  const canMention = $derived(
    !stageShown && selectedText !== null && !me.user.pending && canIn(selectedText, "send_messages"),
  );

  /** A name in a sidebar voice channel: the menu. */
  function personMenu(identity: string, x: number, y: number): void {
    if (identity.startsWith(guestPrefix)) {
      const guest = guests.find((g) => `${guestPrefix}${String(g.id)}` === identity);
      if (guest) guestMenu = { guest, x, y };
      return;
    }
    const member = members.find((m) => String(m.id) === identity);
    if (member) memberMenu = { member, x, y };
  }

  /** A name in a sidebar voice channel clicked: the profile; guests have none, their menu instead. */
  function person(identity: string, anchor: HTMLElement): void {
    if (!identity.startsWith(guestPrefix)) {
      profiles.person(identity, anchor);
      return;
    }
    const r = anchor.getBoundingClientRect();
    personMenu(identity, r.left + 16, r.bottom);
  }

  /** Android 17 (#17): LiveKit may sit in the local network even where the API does not. */
  async function localNetworkFirst(livekitUrl: string): Promise<void> {
    await localNetwork.ensure([hostOf(livekitUrl), hostOf(api.server)]);
  }

  trackCallStatus({
    voice,
    serverName: () => server.name,
    participants: () => participants.length,
    canSpeak: (c) => canIn(c, "speak") && !serverMuted,
  });

  // Audio settings apply at once, also in a running call.
  $effect(() => {
    voice.applyAudio({ ...settings.current }).catch((err: unknown) => {
      console.warn("audio settings", err);
    });
  });

  $effect(() => {
    voice.setWatchQuality(settings.current.watchQuality);
  });

  // Event sounds keep the chosen output awake.
  $effect(() => {
    sounds.follow(settings.current.audioOutput);
  });

  onMount(() =>
    listenPlatform(ctx, {
      voice,
      share,
      shown: () => active,
      activate: onActivate,
      leave: leaveVoice,
      canSpeak: () => holder.canSpeak(),
      openChannel,
      openPending,
      markRead: markChannelRead,
    }),
  );

  // What the rail and the tray show of this server.
  $effect(() => {
    link.name = server.name;
    link.iconVersion = server.iconVersion;
  });
  $effect(() => {
    link.unread = railUnread;
  });
  $effect(() => {
    link.alerts = notifier.alerts;
  });
  $effect(() => {
    link.presence = heartbeat.reported;
  });
  $effect(() => {
    const l = link;
    l.markAllRead = async () => {
      await Promise.all(channels.filter((c) => unreadCount(c) > 0).map((c) => markChannelRead(c)));
    };
    l.openSettings = (area: SettingsArea) => {
      onActivate();
      openSettings(area);
    };
    l.showPhoneCode = () => {
      onActivate();
      dialog = "phone";
    };
    l.signOut = () => {
      onActivate();
      confirmSignOut = true;
    };
  });

  /** Member list requests; only the latest answer counts. */
  let membersRequest = 0;

  async function loadMembers(): Promise<void> {
    const request = ++membersRequest;
    // Member view: no login names of others (#54).
    const asMember = memberView;
    const [list, guestList] = await Promise.all([api.members(), api.guests()]);
    const fresh = list.map((m) => (asMember && m.id !== me.user.id ? withoutUsername(m) : m));
    if (request === membersRequest) {
      members = fresh;
      guests = guestList;
    }
  }

  function withoutUsername(m: Member): Member {
    const out = { ...m };
    delete out.username;
    return out;
  }

  /** Reloads the member list twice shortly after joining or leaving. */
  function refreshMembersSoon(): void {
    for (const ms of [500, 3000]) {
      setTimeout(() => {
        loadMembers().catch((err: unknown) => {
          console.warn("members", err);
        });
      }, ms);
    }
  }

  // Members and channels for everyone let in: polled without push, else a safety net.
  $effect(() => {
    if (me.user.pending) return;
    const every = events.connected ? pushedPollMs : membersPollMs;
    const tick = (): void => {
      loadMembers().catch((err: unknown) => {
        console.warn("members", err);
      });
      loadChannels().catch((err: unknown) => {
        console.warn("channels", err);
      });
    };
    tick();
    const timer = setInterval(tick, every);
    return () => {
      clearInterval(timer);
    };
  });

  keySharing(ctx);

  function pendingChanged(n: number): void {
    pendingCount = n;
    // Someone may have been let in: hand out the channel keys.
    shareKeys(ctx);
  }

  /** Channels of one kind in a new order: shown at once, then saved. */
  function reorder(kind: ChannelKind, ids: number[]): void {
    const byId = new Map(channels.map((c) => [c.id, c]));
    const queue = ids.map((id) => byId.get(id));
    channels = channels.map((c) => (ids.includes(c.id) ? (queue.shift() ?? c) : c));
    void run(async () => {
      try {
        await api.reorderChannels(kind, ids);
      } finally {
        await loadChannels();
      }
    });
  }

  /** After creating or deleting a channel: leaves or closes one that is gone. */
  async function channelsChanged(): Promise<void> {
    await loadChannels();
    if (voice.channel && !channels.some((c) => c.id === voice.channel?.id)) await voice.leave();
    if (selectedText && !channels.some((c) => c.id === selectedText?.id)) selectedText = null;
  }

  /** The account was deleted by its owner: leave voice, forget the session. */
  async function accountDeleted(): Promise<void> {
    dialog = null;
    await voice.leave();
    await onLoggedOut(api.server);
  }

  onMount(() => window.palaver.onUpdateInstalled?.(() => (updateInstalled = true)));

  function logout(): Promise<void> {
    return run(async () => {
      // Web and Android: farewell sound, then leave quietly; desktop: voice-leave (farewell on quit).
      const farewell = !window.palaver.onQuitting;
      if (farewell) {
        await sounds.playToEnd("terminated");
        await voice.leave(null);
      } else {
        await voice.leave("voice-leave");
      }
      try {
        await api.setPresence("offline");
      } catch (err) {
        console.warn("presence", err);
      }
      try {
        await api.logout();
      } finally {
        await onLoggedOut(api.server);
      }
    });
  }

  /** Call shortcuts (shown in the call bar's tooltips). */
  function onKey(e: KeyboardEvent): void {
    if (!voice.channel) return;
    if (shortcut.matches(e, "M") && holder.canSpeak() && !voice.micMissing) {
      e.preventDefault();
      void run(() => voice.toggleMic());
    } else if (shortcut.matches(e, "D")) {
      e.preventDefault();
      void run(() => voice.toggleDeafen());
    }
  }
</script>

<svelte:window onkeydown={onKey} />

<!-- Servers in the background stay mounted and connected; only the shown one is displayed (#135). -->
<div class="view" class:hidden={!active}>
<div
  class="layout"
  data-pane={panes.pane}
  data-swipe={panes.swipe}
  use:paneSwipe={panes}
  style:--nav-width="{navCollapsed ? (rail ? serverRailWidth : railWidth) : width('nav') + (rail ? serverRailWidth : 0)}px"
  style:--members-width="{width('members')}px"
>
  {#snippet stageButtons()}
  <!-- Phones: the call's tools in the top bar (VoiceCall's StageHead only for the minutes' view switch). -->
  {#if voice.channel && !minutes.current && canIn(voice.channel, "speak") && !voice.channel.direct}
    <span class="bar-anchor" bind:this={minutesAnchor}>
      <IconButton icon="notes" size="sm" label={t("minutes.start")} onclick={() => { minutes.openMenu(minutesAnchor); }} />
    </span>
  {/if}
  {#if voiceChat}
    <IconButton
      icon="message"
      size="sm"
      label={chatOpen ? t("voice.chatHide") : t("voice.chatShow")}
      pressed={chatOpen}
      onclick={() => {
        navigate("content", () => { setChatOpen(!chatOpen); });
      }}
    />
  {/if}
{/snippet}

{#snippet dmCallButtons()}
  {#if selectedText}
    <DirectCallButtons video={canCamera(selectedText)} onCall={callPeer} />
  {/if}
{/snippet}

<MobileBar
    pane={panes.pane}
    stageChannel={stageShown ? voice.channel : null}
    selected={selectedText}
    inCall={participants.length}
    dialing={directCalls.dialing && directCalls.outgoing?.channel.id === voice.channel?.id}
    serverName={server.name}
    pending={me.user.pending}
    onNavigate={(p: Pane) => {
      navigate(p);
    }}
    actions={stageShown ? stageButtons : dmCallActive ? dmCallButtons : undefined}
  />

  <nav class="sidebar" class:with-rail={rail && !navCollapsed} aria-label={t("main.navigation")}>
    {#if navCollapsed}
      <SidebarRail
        {api}
        voice={foreignCall?.voice ?? voice}
        servers={rail}
        user={me.user}
        serverName={server.name}
        serverIconVersion={server.iconVersion}
        unread={railUnread}
        canSpeak={foreignCall ? foreignCall.canSpeak() : voice.channel !== null && canIn(voice.channel, "speak") && !serverMuted}
        canHear={foreignCall ? foreignCall.canHear() : !afk.silent}
        profileOpen={profiles.key === "me"}
        onExpand={() => {
          saveLayout({ navCollapsed: false });
        }}
        onServer={() => {
          openSettings("server");
        }}
        onProfile={(anchor: HTMLElement) => { profiles.own(anchor); }}
        onLeave={foreignCall ? foreignCall.leave : leaveVoice}
        {run}
      />
    {:else}
      {#if rail}{@render rail(false)}{/if}
      <div class="sidebar-body">
      <ServerHead
        template={server.header}
        name={server.name}
        subtitle={server.subtitle}
        address={api.server.replace(/^https?:\/\//, "")}
        icon={avatars.serverIcon(api, server.iconVersion)}
        title={can("admin") ? t("server.openAdmin") : t("server.open")}
        onclick={() => {
          openSettings("server");
        }}
        oncontextmenu={(e: MouseEvent) => {
          // Admins: name, picture and head.
          if (!can("admin")) return;
          e.preventDefault();
          openSettings("identity");
        }}
        oncollapse={phone ? undefined : () => { saveLayout({ navCollapsed: true }); }}
      />
      <ChannelList
        {ctx}
        {voice}
        {participants}
        selectedId={selectedText?.id ?? null}
        {stageShown}
        {phone}
        {unreadCount}
        {pendingCount}
        profileKey={profiles.key}
        menuChannelId={channelMenu?.channel.id ?? null}
        onSelect={selectText}
        onJoin={(c: Channel) => void joinVoice(c)}
        onOpenChat={openVoiceChat}
        onChannelMenu={(c: Channel, x: number, y: number) => (channelMenu = { channel: c, x, y })}
        onPerson={person}
        onPersonMenu={personMenu}
        onCreate={(kind: ChannelKind) => (channelDialog = { kind: "create", channelKind: kind })}
        onReorder={reorder}
        onDialog={(d: "pending" | "direct" | "invite" | "roles") => (dialog = d)}
      />
      {#if voice.channel && !stageShown}
        <VoiceCallPanel
          {voice}
          channel={voice.channel.name}
          canSpeak={canIn(voice.channel, "speak") && !serverMuted}
          canHear={!afk.silent}
          onOpen={showCall}
          onLeave={leaveVoice}
          {run}
        />
      {:else if foreignCall}
        <VoiceCallPanel
          voice={foreignCall.voice}
          channel={foreignCall.label()}
          canSpeak={foreignCall.canSpeak()}
          canHear={foreignCall.canHear()}
          onOpen={foreignCall.open}
          onLeave={() => void foreignCall.leave()}
          {run}
        />
      {/if}
      <UserPanel
        {api}
        user={me.user}
        status={heartbeat.reported}
        profileOpen={profiles.key === "me"}
        onProfile={(anchor: HTMLElement) => { profiles.own(anchor); }}
        onSettings={() => (dialog = "settings")}
        onSignOut={() => (confirmSignOut = true)}
      />
      </div>
    {/if}
    {#if !navCollapsed && !phone}
      <Splitter
        at="right"
        grow="right"
        value={width("nav")}
        {...layoutLimits.nav}
        label={t("main.resizeNav")}
        onChange={(w: number) => dragging.set("nav", w)}
        onCommit={(w: number) => { commitWidth("nav", w); }}
      />
    {/if}
  </nav>

  <main>
    {#if !me.user.pending && !phone && !membersHidden}
      <!-- The member list's grip on main's right edge. -->
      <span class="members-grip">
        <Splitter
          at="right"
          grow="left"
          value={width("members")}
          {...layoutLimits.members}
          label={t("main.resizeMembers")}
          onChange={(w: number) => dragging.set("members", w)}
          onCommit={(w: number) => { commitWidth("members", w); }}
        />
      </span>
    {/if}
    <MainBanners
      {voice}
      {afk}
      pending={me.user.pending}
      landing={landing?.name ?? ""}
      {welcome}
      onDismissWelcome={() => (welcome = false)}
      {aloneAsMember}
      {updateInstalled}
      {error}
      note={minutes.note}
      {stageShown}
    />

    {#if stageShown && voice.channel}
      <VoiceCall
        {ctx}
        {voice}
        {panes}
        channel={voice.channel}
        {voiceChat}
        {chatOpen}
        onChatOpen={setChatOpen}
        serverName={server.name}
        {serverMuted}
        silent={afk.silent}
        {minutes}
        {expandedScreen}
        onExpand={(identity: string | null) => (expandedScreen = identity)}
        {showMembersToggle}
        {membersHidden}
        onToggleMembers={toggleMembers}
        chatWidth={width("voiceChat")}
        onChatResize={(w: number) => dragging.set("voiceChat", w)}
        onChatResizeCommit={(w: number) => { commitWidth("voiceChat", w); }}
        {avatarOf}
        profileKey={profiles.key}
        onAuthor={(authorId: number, anchor: HTMLElement, messageId: number) => { profiles.author(authorId, anchor, messageId); }}
        onRead={channelRead}
        onOpenMessage={openMessage}
        onToggleShare={() => void share.toggle()}
        onSettings={() => {
          openSettings("audio");
        }}
        onLeave={leaveVoice}
        dialing={directCalls.dialing && directCalls.outgoing?.channel.id === voice.channel.id}
      />
    {:else if selectedText}
      <TextChannel
        {api}
        {events}
        channel={selectedText}
        {me}
        {members}
        canSend={!me.user.pending && canIn(selectedText, "send_messages")}
        canAttach={!me.user.pending && canIn(selectedText, "attach_files")}
        onRead={channelRead}
        onOpenMessage={openMessage}
        openAuthor={profiles.key}
        onAuthor={(authorId: number, anchor: HTMLElement, messageId: number) => { profiles.author(authorId, anchor, messageId); }}
        focusMessage={focusTarget?.channel === selectedText.id ? focusTarget.message : null}
        onFocused={() => (focusTarget = null)}
        forwardTargets={channels.filter(
          (c) => c.kind === "text" && !c.landing && !me.user.pending && canIn(c, "send_messages"),
        )}
      >
        {#snippet headerEnd()}
          {#if dmCallActive && selectedText && !phone}
            <DirectCallButtons video={canCamera(selectedText)} onCall={callPeer} />
          {/if}
          {#if showMembersToggle}
            <MembersToggle hidden={membersHidden} onToggle={toggleMembers} />
          {/if}
        {/snippet}
        {#snippet aboveComposer()}
          <!-- Phones: the running call above the composer. -->
          {#if phone && voice.channel}
            <VoiceCallPanel
              {voice}
              channel={server.name ? `${voice.channel.name} · ${server.name}` : voice.channel.name}
              canSpeak={canIn(voice.channel, "speak") && !serverMuted}
              canHear={!afk.silent}
              onOpen={showCall}
              onLeave={leaveVoice}
              {run}
            />
          {:else if phone && foreignCall}
            <VoiceCallPanel
              voice={foreignCall.voice}
              channel={foreignCall.label()}
              canSpeak={foreignCall.canSpeak()}
              canHear={foreignCall.canHear()}
              onOpen={foreignCall.open}
              onLeave={() => void foreignCall.leave()}
              {run}
            />
          {/if}
        {/snippet}
      </TextChannel>
    {:else}
      <p class="empty">{t("main.pickChannel")}</p>
    {/if}
  </main>

  {#if !me.user.pending && !membersHidden}
    <MemberList
      {api}
      {members}
      {channels}
      openKey={profiles.key}
      onOpen={(m: Member, anchor: HTMLElement) => void profiles.show(m, anchor, "left", `list:${String(m.id)}`)}
      onContext={(m: Member, x: number, y: number) => (memberMenu = { member: m, x, y })}
    />
  {/if}
</div>

{#if dialog === "about"}<About onClose={() => (dialog = null)} />{/if}
{#if dialog === "settings"}
  <!-- Own chunk, loaded on first open. -->
  {#await import("./Settings.svelte") then { default: Settings }}
    <Settings
      isAdmin={account.member_permissions !== undefined}
      initialTab={settingsTab}
      initialDetail={settingsDetail}
      server={{
        api,
        me,
        voice,
        onIconChanged: (version: number | null) => (server.iconVersion = version),
        onNameChanged: (name: string) => (server.name = name),
        onSubtitleChanged: (subtitle: string) => (server.subtitle = subtitle),
        onHeaderChanged: (h: HeaderTemplate) => (server.header = h),
        onUserChanged,
        onAccountDeleted: accountDeleted,
      }}
      onClose={() => {
        dialog = null;
        settingsTab = "general";
      }}
      onAbout={() => (dialog = "about")}
    />
  {/await}
{/if}
{#if dialog === "link"}
  <LinkDeviceDialog {api} onClose={() => (dialog = null)} />
{/if}
{#if dialog === "phone"}
  <PhoneCodeDialog {api} onClose={() => (dialog = null)} />
{/if}
{#if confirmSignOut}
  <SignOutConfirm
    channel={voice.channel?.name ?? null}
    onConfirm={() => void logout()}
    onClose={() => (confirmSignOut = false)}
  />
{/if}
{#if dialog === "pending"}
  <PendingDialog {api} onChanged={pendingChanged} onClose={() => (dialog = null)} />
{/if}
{#if dialog === "invite"}
  <InviteDialog
    {api}
    voiceChannels={realChannels.filter((c) => c.kind === "voice" && c.id !== afk.setting?.channel_id)}
    onClose={() => (dialog = null)}
  />
{/if}
{#if dialog === "dogan"}<DoganConsent {api} onClose={() => (dialog = null)} />{/if}
{#if dialog === "direct"}
  <DirectPicker
    {api}
    {members}
    meId={me.user.id}
    onPick={(id: number) => void openDirect(id)}
    onClose={() => (dialog = null)}
  />
{/if}
{#if dialog === "roles"}
  <RolesDialog {api} onChanged={permissionsChanged} onClose={() => (dialog = null)} />
{/if}
{#if share.sheet && voice.channel}
  <ShareSheet {share} channel={voice.channel.name} />
{/if}
{#if settingsFor}
  <ChannelSettingsDialog
    {api}
    channel={settingsFor}
    userId={me.user.id}
    {events}
    onDone={permissionsChanged}
    onClose={() => (settingsFor = null)}
  />
{/if}
<MinutesDialogs session={minutes} />
{#if channelMenu}
  <ChannelMenu
    {ctx}
    {voice}
    channel={channelMenu.channel}
    x={channelMenu.x}
    y={channelMenu.y}
    onClose={() => (channelMenu = null)}
    onJoin={(c: Channel) => void joinVoice(c)}
    onLeave={() => void leaveVoice()}
    onOpenChat={openVoiceChat}
    onMarkRead={markChannelRead}
    onEdit={(c: Channel) => (settingsFor = c)}
    onDelete={(c: Channel) => (channelDialog = { kind: "delete", channel: c })}
  />
{/if}
{#if memberMenu}
  <MemberMenu
    {ctx}
    {voice}
    member={memberMenu.member}
    x={memberMenu.x}
    y={memberMenu.y}
    {canMention}
    onClose={() => (memberMenu = null)}
    onEditProfile={() => { openSettings("profile", true); }}
    onDirect={(id: number) => void openDirect(id)}
    onManage={(m: Member) => (memberFor = m)}
    onModerated={refreshMembersSoon}
  />
{/if}
{#if guestMenu}
  <GuestMenu
    {ctx}
    guest={guestMenu.guest}
    x={guestMenu.x}
    y={guestMenu.y}
    onClose={() => (guestMenu = null)}
    onModerated={refreshMembersSoon}
  />
{/if}
{#if profiles.open}
  {@const open = profiles.open}
  {@const shown = members.find((m) => m.id === open.member.id) ?? open.member}
  {@const self = shown.id === me.user.id}
  {#key open.key}
    <ProfileCard
      {api}
      member={shown}
      {channels}
      roles={profiles.roles}
      {self}
      showUsername={self || can("admin")}
      anchor={open.anchor}
      placement={open.placement}
      onClose={() => (profiles.open = null)}
      onEdit={self ? () => { openSettings("profile", true); } : undefined}
      onLinkDevice={self && window.palaver.scanQrCode ? () => (dialog = "link") : undefined}
      onPhoneCode={self && !window.palaver.scanQrCode ? () => (dialog = "phone") : undefined}
      onMessage={!self && !me.user.pending && can("send_messages") ? () => void openDirect(shown.id) : undefined}
      onMention={!self && canMention ? () => { insertIntoComposer(`@${shown.display_name} `); } : undefined}
      onCall={!self && !me.user.pending && can("connect") && can("send_messages") ? (video: boolean) => void callMember(shown.id, video) : undefined}
      canVideo={window.palaver.canUseCamera !== false && can("camera")}
    />
  {/key}
{/if}
{#if directCalls.incoming[0]}
  {@const call = directCalls.incoming[0]}
  {@const dm = channels.find((c) => c.id === call.channel_id)}
  <IncomingCall
    {api}
    {call}
    caller={members.find((m) => m.id === call.caller_id)}
    serverName={rail ? server.name : ""}
    canCamera={dm !== undefined && canCamera(dm)}
    onAccept={(camera: boolean) => {
      onActivate();
      void run(() => directCalls.accept(call, camera));
    }}
    onDecline={() => void run(() => directCalls.decline(call))}
  />
{/if}
{#if memberFor}
  {@const vc = memberFor.voice ? channels.find((c) => c.id === memberFor?.voice?.channel_id) : undefined}
  <MemberDialog
    {api}
    member={memberFor}
    {channels}
    isAdmin={can("admin")}
    canModerateVoice={vc !== undefined && canIn(vc, "moderate")}
    self={memberFor.id === me.user.id}
    onChanged={permissionsChanged}
    onClose={() => (memberFor = null)}
  />
{/if}
{#if channelDialog}
  <ChannelDialogs
    {api}
    dialog={channelDialog}
    position={channels.length}
    onDone={channelsChanged}
    onClose={() => (channelDialog = null)}
  />
{/if}
{#if share.pickerOpen}
  <ScreenPicker
    sources={share.pickerSources}
    audioAllowed={voice.shareAudioAllowed}
    onPick={(id: string, audio: AudioChoice) => share.start(id, audio)}
    onCancel={() => {
      share.closePicker();
    }}
  />
{/if}
</div>

<style>
  .view {
    display: contents;
  }

  .view.hidden {
    display: none;
  }

  .sidebar.with-rail {
    flex-direction: row;
  }

  .sidebar-body {
    flex: 1;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .layout {
    height: 100%;
    display: grid;
    grid-template-columns: var(--nav-width) minmax(0, 1fr) var(--members-width);
  }

  /* Pending accounts have no member list: two columns. */
  .layout:not(:has(> .members)) {
    grid-template-columns: var(--nav-width) minmax(0, 1fr);
  }

  /* Narrow windows drop the member list. */
  @media (width < 1100px) {
    .layout {
      grid-template-columns: var(--nav-width) minmax(0, 1fr);
    }

    .layout > :global(.members),
    .members-grip {
      display: none;
    }
  }

  /* Phones: one pane at a time under the top bar. */
  @media (width < 700px) {
    .layout,
    .layout:not(:has(> .members)) {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: auto minmax(0, 1fr);
    }

    /* Only the shown pane is displayed; it carries the transition name (navigate). */
    .layout > .sidebar,
    .layout > main,
    .layout > :global(.members) {
      display: none;
      view-transition-name: pane;
    }

    .layout[data-pane="nav"] > .sidebar,
    .layout[data-pane="content"] > main,
    .layout[data-pane="members"] > :global(.members) {
      display: flex;
    }

    /* Swiping (lib/pane-swipe.ts): the pane coming in shows under the shown one, in the same cell. */
    .layout > .sidebar,
    .layout > main,
    .layout > :global(.members) {
      grid-area: 2 / 1;
    }

    .layout[data-swipe="nav"] > .sidebar,
    .layout[data-swipe="content"] > main,
    .layout[data-swipe="members"] > :global(.members) {
      display: flex;
    }

    .layout[data-swipe] {
      overflow: hidden;
    }

    .layout[data-swipe] > main {
      background: var(--bg-200);
    }

    .layout > main {
      padding: var(--space-3);
      --main-bleed: var(--space-3);
    }
  }

  .sidebar {
    position: relative;
    min-width: 0;
    background: var(--bg-100);
    display: flex;
    flex-direction: column;
    min-height: 0;
  }

  .members-grip {
    position: absolute;
    top: 0;
    right: 0;
    bottom: 0;
  }

  main {
    position: relative;
    display: flex;
    flex-direction: column;
    min-height: 0;
    padding: var(--space-5);
    gap: var(--space-4);
    /* How far lists may reach into the padding; never past it, or a phone's viewport grows. */
    --main-bleed: var(--space-4);
  }

  .empty {
    margin: auto;
    color: var(--fg-muted);
  }
</style>
