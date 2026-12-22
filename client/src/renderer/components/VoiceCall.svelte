<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { layoutLimits, stageSplitInitial, type StageView } from "../../shared/bridge";
  import type { Channel } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import { saveLayout } from "../lib/layout";
  import type { MainContext } from "../lib/main-context";
  import type { MinutesSession } from "../lib/minutes-session.svelte";
  import type { Panes } from "../lib/panes.svelte";
  import { settings } from "../lib/settings.svelte";
  import { screenPtt, type Voice, type VoiceMember } from "../lib/voice.svelte";
  import CallMinutes from "./CallMinutes.svelte";
  import MembersToggle from "./MembersToggle.svelte";
  import StageTiles from "./StageTiles.svelte";
  import StreamDebugPanel from "./StreamDebugPanel.svelte";
  import TextChannel from "./TextChannel.svelte";
  import VoiceCallPanel from "./VoiceCallPanel.svelte";
  import CallBar from "./ui/CallBar.svelte";
  import EmojiText from "./ui/EmojiText.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";
  import PushToTalkButton from "./ui/PushToTalkButton.svelte";
  import Segmented from "./ui/Segmented.svelte";
  import SplitPane from "./ui/SplitPane.svelte";
  import Splitter from "./ui/Splitter.svelte";

  // The call: stage (head, tiles and minutes, call bar) and the voice channel's chat beside it.

  interface Props {
    ctx: MainContext;
    voice: Voice;
    panes: Panes;
    /** The joined voice channel (voice.channel). */
    channel: Channel;
    /** The same from the channel list; null until loaded. */
    voiceChat: Channel | null;
    chatOpen: boolean;
    onChatOpen: (open: boolean) => void;
    serverName: string;
    /** Muted by a moderator. */
    serverMuted: boolean;
    /** In the AFK channel. */
    silent: boolean;
    minutes: MinutesSession;
    /** The stage's expanded screen (identity). */
    expandedScreen: string | null;
    onExpand: (identity: string | null) => void;
    showMembersToggle: boolean;
    membersHidden: boolean;
    onToggleMembers: () => void;
    chatWidth: number;
    onChatResize: (w: number) => void;
    onChatResizeCommit: (w: number) => void;
    avatarOf: (m: VoiceMember) => string | undefined;
    profileKey: string | null;
    onAuthor: (authorId: number, anchor: HTMLElement, messageId: number) => void;
    onRead: (channelId: number, messageId: number) => void;
    onOpenMessage: (channelId: number, messageId: number) => boolean;
    onToggleShare: () => void;
    /** Opens the audio settings. */
    onSettings: () => void;
    onLeave: () => void;
    /** 1:1 call ringing at the other end. */
    dialing?: boolean;
  }

  let {
    ctx,
    voice,
    panes,
    channel,
    voiceChat,
    chatOpen,
    onChatOpen,
    serverName,
    serverMuted,
    silent,
    minutes,
    expandedScreen,
    onExpand,
    showMembersToggle,
    membersHidden,
    onToggleMembers,
    chatWidth,
    onChatResize,
    onChatResizeCommit,
    avatarOf,
    profileKey,
    onAuthor,
    onRead,
    onOpenMessage,
    onToggleShare,
    onSettings,
    onLeave,
    dialing = false,
  }: Props = $props();

  const phone = $derived(panes.phone.current);
  const withChat = $derived(chatOpen && voiceChat !== null);
  const canSpeak = $derived(ctx.canIn(channel, "speak") && !serverMuted);
  const label = $derived(serverName ? `${channel.name} · ${serverName}` : channel.name);
  /** The split while dragged; saved when let go. */
  let draggedSplit = $state<number | null>(null);
  const stageSplit = $derived(draggedSplit ?? settings.current.layout.stageSplit);
  /** Height of the stream debugging panel above the call bar. */
  let debugHeight = $state(0);
  let stageTools = $state<HTMLElement>();
  const current = $derived(minutes.current);
</script>

<div class={["call", withChat && "with-chat"]}>
  <section
    class="stage"
    aria-label={t("main.inVoice", { name: channel.name })}
    style:--debug-height="{settings.current.shareStats ? debugHeight : 0}px"
  >
    <!-- Phones: minutes and chat sit in the top bar (MobileBar); the row stays for the view switch. -->
    {#if !phone || current}
    <div class="stage-head">
      <h1 class="title-md heading">
        {#if channel.direct}<Icon name="phone" size={22} />{:else}<Icon name="speaker" size={22} />{/if}
        <EmojiText text={channel.name} />
        {#if dialing}<span class="dialing">{t("call.dialing")}</span>{/if}
      </h1>
      <span class="stage-tools" bind:this={stageTools}>
        {#if current}
          <!-- Each person's own view while minutes run (StageHead). -->
          {#if phone}
            <Segmented
              size="sm"
              label={t("stage.view")}
              value={minutes.view === "video" ? "video" : "minutes"}
              options={[
                { value: "video", label: t("stage.phoneVideo") },
                { value: "minutes", label: t("stage.phoneMinutes") },
              ]}
              onChange={(v: string) => {
                minutes.view = v === "minutes" ? "minutes" : "video";
              }}
            />
          {:else}
            <Segmented
              size="sm"
              label={t("stage.view")}
              value={minutes.view}
              options={[
                { value: "split", label: t("stage.split") },
                { value: "video", label: t("stage.video") },
                { value: "minutes", label: t("stage.minutes") },
              ]}
              onChange={(v: StageView) => {
                minutes.view = v;
              }}
            />
          {/if}
          {#if !phone}<span class="stage-sep" aria-hidden="true"></span>{/if}
        {:else if !phone && ctx.canIn(channel, "speak") && !channel.direct}
          <IconButton
            icon="notes"
            size="sm"
            label={t("minutes.start")}
            onclick={() => {
              minutes.openMenu(stageTools);
            }}
          />
        {/if}
        {#if voiceChat && !phone}
          <IconButton
            icon="message"
            size="sm"
            label={chatOpen ? t("voice.chatHide") : t("voice.chatShow")}
            pressed={chatOpen}
            onclick={() => {
              // Phones: the chat takes the tiles' place, cross-fading.
              panes.navigate("content", () => {
                onChatOpen(!chatOpen);
              });
            }}
          />
        {/if}
        {#if showMembersToggle}
          <MembersToggle hidden={membersHidden} onToggle={onToggleMembers} />
        {/if}
      </span>
    </div>
    {/if}
    {#if !(withChat && phone)}
      <!-- Tiles, and below them the running minutes: split, video or minutes per person (phones: one of both). -->
      <SplitPane
        show={!current
          ? "top"
          : phone
            ? minutes.view === "video"
              ? "top"
              : "bottom"
            : minutes.view === "split"
              ? "both"
              : minutes.view === "video"
                ? "top"
                : "bottom"}
        value={stageSplit}
        initial={stageSplitInitial}
        topLabel={t("stage.phoneVideo")}
        bottomLabel={t("minutes.title")}
        onChange={(v: number) => {
          draggedSplit = v;
        }}
        onCommit={(v: number) => {
          draggedSplit = null;
          saveLayout({ stageSplit: v });
        }}
      >
        {#snippet top()}
          <StageTiles {voice} run={ctx.run} {avatarOf} {expandedScreen} {onExpand} direct={channel.direct} />
        {/snippet}
        {#snippet bottom()}
          {#if current}
            <CallMinutes api={ctx.api} members={ctx.members} session={minutes} sync={current} {phone} />
          {/if}
        {/snippet}
      </SplitPane>
    {/if}
    {#if phone && !withChat && screenPtt && settings.current.voiceMode === "ptt" && canSpeak}
      <div class="talk">
        <PushToTalkButton
          active={voice.pttHeld}
          onPress={() => { voice.pressTalk(true); }}
          onRelease={() => { voice.pressTalk(false); }}
        />
      </div>
    {/if}
    <!-- Phones with the chat open: the chat's call panel replaces the bar. -->
    {#if !(phone && withChat)}
      <div class="callbar">
        {#if settings.current.shareStats}
          <div class="debug" bind:offsetHeight={debugHeight}><StreamDebugPanel {voice} /></div>
        {/if}
        <CallBar
          dock={phone}
          channel={phone ? label : channel.name}
          connecting={voice.connecting}
          muted={!voice.micOn}
          micDevice={voice.micDevice}
          mutedHint={voice.joinedMuted && !voice.micOn}
          onMutedHintClose={() => (voice.joinedMuted = false)}
          deafened={voice.deafened}
          sharing={voice.sharing}
          {canSpeak}
          micMissing={voice.micMissing}
          canHear={!silent}
          canShare={ctx.canIn(channel, "screen_share")}
          shareSupported={(window.palaver.platform !== "android" || !!window.palaver.captureScreen) &&
            window.palaver.canShareScreen !== false}
          cameraOn={voice.cameraOn}
          cameraStarting={voice.cameraStarting}
          canCamera={ctx.canIn(channel, "camera") && voice.cameraAllowed}
          cameraSupported={window.palaver.canUseCamera !== false}
          onToggleMute={() => ctx.run(() => voice.toggleMic())}
          onToggleDeafen={() => ctx.run(() => voice.toggleDeafen())}
          onToggleCamera={() => void ctx.run(() => voice.toggleCamera())}
          {onToggleShare}
          {onSettings}
          {onLeave}
        />
      </div>
    {/if}
  </section>
  {#if withChat && voiceChat}
    <div class="voice-chat" style:--voice-chat-width="{chatWidth}px">
      {#if !phone}
        <Splitter
          at="left"
          grow="left"
          value={chatWidth}
          {...layoutLimits.voiceChat}
          label={t("main.resizeVoiceChat")}
          onChange={onChatResize}
          onCommit={onChatResizeCommit}
        />
      {/if}
      {#key voiceChat.id}
        <TextChannel
          api={ctx.api}
          events={ctx.events}
          channel={voiceChat}
          me={ctx.me}
          members={ctx.members}
          canSend={!ctx.me.user.pending && ctx.canIn(voiceChat, "send_messages")}
          canAttach={!ctx.me.user.pending && ctx.canIn(voiceChat, "attach_files")}
          compact={!phone}
          {onRead}
          {onOpenMessage}
          openAuthor={profileKey}
          {onAuthor}
        >
          {#snippet aboveComposer()}
            {#if phone}
              <VoiceCallPanel
                {voice}
                channel={label}
                {canSpeak}
                canHear={!silent}
                onOpen={() => {
                  panes.navigate("content", () => {
                    onChatOpen(false);
                  });
                }}
                {onLeave}
                run={ctx.run}
              />
            {/if}
          {/snippet}
        </TextChannel>
      {/key}
    </div>
  {/if}
</div>

<style>
  .dialing {
    margin-left: var(--space-2);
    font: 400 var(--pv-ts-label) var(--pv-sans);
    color: var(--fg-muted);
  }

  /* The stage, and beside it (phones: below) the voice channel's chat. */
  .call {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: var(--space-4);
    container-type: inline-size;
  }

  /* Too narrow for stage and chat side by side: the chat goes below. */
  @container (width < 720px) {
    .call.with-chat {
      flex-direction: column;
    }

    .call.with-chat .stage {
      min-width: 0;
      flex: 1 1 50%;
    }

    .call.with-chat .voice-chat {
      min-width: 0;
      flex: 1 1 50%;
      padding-left: 0;
      border-left: none;
    }

    .call.with-chat .voice-chat :global(.splitter) {
      display: none;
    }
  }

  .heading {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }

  .heading :global(.pv-icon) {
    color: var(--fg-muted);
  }

  /* StageHead: on a narrow stage the tools wrap below the title (#125). */
  .stage-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    min-width: 0;
  }

  .stage-head .heading {
    min-width: 0;
  }

  .stage-tools {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    align-items: center;
    gap: var(--space-1);
    min-width: 0;
    margin-left: auto;
  }

  /* The split fills the stage between head and call bar. */
  .stage > :global(.pv-split) {
    flex: 1;
    height: auto;
  }

  /* StageHeadSep: between the view switch and the icon tools. */
  .stage-sep {
    width: 1px;
    height: 24px;
    background: var(--line);
    margin: 0 var(--space-2);
  }

  /* Keeps its dragged width while the stage has room; gives way first. */
  .voice-chat {
    position: relative;
    flex: 0 1 var(--voice-chat-width);
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    padding-left: var(--space-4);
    border-left: 1px solid var(--line);
  }

  .stage {
    position: relative;
    min-width: 440px;
    flex: 1;
    /* Container for the call bar's narrow mode. */
    container-type: inline-size;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    /* Room for the floating call bar and the debugging panel. */
    padding-bottom: calc(88px + var(--debug-height, 0px));
  }

  /* The bar with status needs about 500 px; narrower stages drop the status. */
  @container (width < 540px) {
    .callbar :global(.pv-callbar__status),
    .callbar :global(.pv-callbar__sep:first-of-type) {
      display: none;
    }
  }

  /* Beside the chat on small windows and tablets: the controls shrink with the stage. */
  @media (width >= 700px) {
    @container (width < 400px) {
      .callbar :global(.pv-callbar) {
        box-sizing: border-box;
        width: 100%;
        max-width: 320px;
        gap: var(--space-1);
      }

      .callbar :global(.pv-callbar__sep) {
        display: none;
      }

      /* The mic sits in its hint's wrapper. */
      .callbar :global(.pv-callbar > *) {
        flex: 1 1 0;
        min-width: 0;
      }

      .callbar :global(.pv-iconbtn) {
        width: 100%;
        height: auto;
        aspect-ratio: 1;
      }
    }
  }

  /* Centred; the debugging panel above is wider than the bar (StreamDebugPanel). */
  .callbar {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
  }

  .debug {
    box-sizing: border-box;
    display: flex;
    justify-content: center;
    width: 100%;
    padding-bottom: var(--space-2);
  }

  /* Phones: the Android design's call stage; talk key in the free space, call bar docked at the bottom edge. */
  @media (width < 700px) {
    /* The top bar names the channel. */
    .stage-head .heading {
      display: none;
    }

    .call.with-chat {
      flex-direction: column;
    }

    .call.with-chat .stage {
      flex: 0 0 auto;
      padding-bottom: 0;
    }

    .stage {
      min-width: 0;
      padding-bottom: 0;
      gap: var(--space-2);
    }

    .voice-chat {
      flex: 1;
      padding-left: 0;
      border-left: none;
    }

    .talk {
      flex: 1;
      display: flex;
      align-items: center;
      justify-content: center;
    }

    .callbar,
    .call.with-chat .callbar {
      position: static;
      align-items: stretch;
      margin: auto calc(-1 * var(--space-3)) calc(-1 * var(--space-3));
    }

    .talk + .callbar {
      margin-top: 0;
    }

    .callbar :global(.pv-callbar) {
      max-width: 100%;
    }

    /* Docked: room for the status line again. */
    .callbar :global(.pv-callbar__status) {
      display: flex;
      min-width: 0;
      flex: 1;
    }
  }
</style>
