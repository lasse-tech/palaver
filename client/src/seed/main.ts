// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// palaver-seed: demo community "Night Owls" on a fresh local palaverd (#121).
// Keeps Brom, Nyx and Tamsin in "Questen" until stopped; uses lib/account.ts and lib/e2ee.ts.

import { scrypt as scryptCallback } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { parseArgs } from "node:util";

import {
  AudioFrame,
  AudioSource,
  LocalAudioTrack,
  LocalVideoTrack,
  Room,
  TrackPublishOptions,
  TrackSource,
  VideoBufferType,
  VideoFrame,
  VideoSource,
} from "@livekit/rtc-node";
import jpeg from "jpeg-js";

import { prepareKeys, register } from "../renderer/lib/account";
import { Api, type Channel, normalizeServer } from "../renderer/lib/api";
import {
  encryptSignedMessage,
  exportChannelKey,
  fromBase64,
  type Identity,
  newChannelKey,
  sealChannelKey,
  signerFor,
  signIdentityBinding,
  signKeySlot,
  toBase64,
} from "../renderer/lib/e2ee";

const usage = `palaver-seed – the demo community "Night Owls" on a fresh local palaverd

  palaver-seed --server URL --invite CODE --assets DIR [--lang de|en]
               [--screen FILE] [--login FILE]

  --invite  an Admin invite (palaverd invite -role Admin); Kestrel takes it
  --assets  directory with avatars/ and screens/
  --screen  the picture Nyx shares, in screens/ (default wow-cenarion-enclave.jpg)
  --login   where Kestrel's sign-in goes (server, username, password)

Stays running with Brom, Nyx and Tamsin in "Questen" until Ctrl-C.`;

type Lang = "de" | "en";

/** Password of every demo account. */
const password = "night-owls-demo";

// --- the community ---------------------------------------------------------

interface Person {
  username: string;
  name: string;
  avatar: string;
}

const people = {
  kestrel: { username: "kestrel", name: "Kestrel", avatar: "kestrel.png" },
  brom: { username: "brom", name: "Brom", avatar: "brom.png" },
  nyx: { username: "nyx", name: "Nyx", avatar: "nyx.png" },
  tamsin: { username: "tamsin", name: "Tamsin", avatar: "tamsin.png" },
  oskar: { username: "oskar", name: "Oskar", avatar: "oskar.png" },
} satisfies Record<string, Person>;

type Who = keyof typeof people;

const serverName = "Night Owls";
/** Created after the landing channel. */
const textChannels = ["raid-planung", "builds", "clips", "off-topic"];
const voiceChannels = ["Questen", "Dungeon-Truppe", "Chillen", "AFK"];
/** Channels with messages and voice members. */
const chatChannel = "raid-planung";
const voiceChannel = "Questen";

const messages: Record<Lang, [Who, string][]> = {
  de: [
    ["kestrel", "Raid heute um 20:00 — wer ist dabei?"],
    ["brom", "Bin dabei. Bringe den Tank-Build von letzter Woche mit."],
    ["nyx", "Ich auch, komme aber 10 Minuten später."],
    ["tamsin", "Heilerin hier ✋ Haben wir genug Tränke?"],
    ["kestrel", "Ich stelle vorher noch einen Stapel her."],
    ["oskar", "Heute klappt's bei mir nicht, sorry. Sonntag ginge."],
    ["kestrel", "Kein Problem. Plan: **20:00** Treffen in *Questen*, Pull um 20:15. Tamsin sagt die Cooldowns an."],
    ["tamsin", "Mach ich. Brom, denk an den Schild vor Phase zwei 😄"],
    ["brom", "Das war EIN Mal 😅"],
    ["nyx", "Gehe jetzt in den Sprachkanal und teile meinen Bildschirm mit der Route."],
  ],
  en: [
    ["kestrel", "Raid tonight at 8 pm — who's in?"],
    ["brom", "I'm in. Bringing last week's tank build."],
    ["nyx", "Me too, but I'll be 10 minutes late."],
    ["tamsin", "Healer here ✋ Do we have enough potions?"],
    ["kestrel", "I'll brew another stack before we start."],
    ["oskar", "Can't make it tonight, sorry. Sunday would work."],
    ["kestrel", "No problem. Plan: meet in *Questen* at **8 pm**, pull at 8:15. Tamsin calls the cooldowns."],
    ["tamsin", "Will do. Brom, remember the shield before phase two 😄"],
    ["brom", "That was ONE time 😅"],
    ["nyx", "Heading into voice now, sharing my screen with the route."],
  ],
};

// --- signing in ------------------------------------------------------------

/** scrypt per docs/e2ee.md, as window.palaver.scrypt. */
function scrypt(pass: string, salt: Uint8Array): Promise<Uint8Array> {
  return new Promise((resolve, reject) => {
    scryptCallback(pass.normalize("NFKC"), salt, 32, { N: 2 ** 17, r: 8, p: 1, maxmem: 256 * 1024 * 1024 }, (err, key) => {
      if (err) reject(err);
      else resolve(new Uint8Array(key));
    });
  });
}
Object.assign(globalThis, { window: { palaver: { scrypt } } });

interface Member {
  person: Person;
  api: Api;
  userId: number;
  identity: Identity;
}

async function enroll(server: string, invite: string, person: Person): Promise<Member> {
  const keys = await prepareKeys(password);
  const res = await register(server, invite, person.username, person.name, keys, false);
  const api = new Api(server, res.token);
  // Publishes the signing key and the signature over the X25519 key (version 3).
  const signer = await signerFor(keys.identity);
  await api.setSigningKey(toBase64(signer.publicKey));
  await api.setIdentityBinding(toBase64(await signIdentityBinding(signer, res.user.id, keys.identity.publicKey)));
  return { person, api, userId: res.user.id, identity: keys.identity };
}

async function picture(dir: string, file: string): Promise<Blob> {
  const type = file.endsWith(".png") ? "image/png" : "image/jpeg";
  return new Blob([await readFile(join(dir, file))], { type });
}

// --- channels and messages ---------------------------------------------------

async function createChannels(api: Api): Promise<Channel[]> {
  const existing = await api.channels();
  const texts = existing.filter((c) => c.kind === "text");
  for (const [i, name] of textChannels.entries()) {
    await api.createChannel("text", name, texts.length + i);
  }
  for (const [i, name] of voiceChannels.entries()) {
    await api.createChannel("voice", name, i);
  }
  return api.channels();
}

function channelNamed(channels: Channel[], name: string): Channel {
  const channel = channels.find((c) => c.name === name);
  if (!channel) throw new Error(`no channel ${name}`);
  return channel;
}

/** Key version 1 of a new channel, sealed to every member and signed by the creator. */
async function createChannelKey(creator: Member, channel: number): Promise<CryptoKey> {
  const missing = await creator.api.missingChannelKeys(channel);
  if (missing.version !== 0) throw new Error(`channel ${String(channel)} has a key already`);
  const key = await newChannelKey();
  const raw = await exportChannelKey(key);
  const signer = await signerFor(creator.identity);
  const keys = await Promise.all(
    missing.recipients.map(async (r) => {
      const recipientKey = fromBase64(r.public_key);
      const sealed = await sealChannelKey(raw, recipientKey, channel, 1);
      return {
        user_id: r.user_id,
        sealed: toBase64(sealed),
        signature: toBase64(await signKeySlot(signer, channel, 1, r.user_id, recipientKey, sealed)),
      };
    }),
  );
  await creator.api.addChannelKeys(channel, 1, keys);
  return key;
}

async function postAll(crew: Record<Who, Member>, channel: number, key: CryptoKey, lang: Lang): Promise<void> {
  for (const [who, text] of messages[lang]) {
    const m = crew[who];
    const body = await encryptSignedMessage(key, channel, m.userId, 1, text, await signerFor(m.identity));
    await m.api.postMessage(channel, { key_version: 1, body: toBase64(body) });
  }
}

// --- the voice channel -------------------------------------------------------

const sampleRate = 48_000;
/** 10 ms of audio per frame. */
const frameSamples = sampleRate / 100;

async function enterVoice(m: Member, channel: number): Promise<Room> {
  const { url, token } = await m.api.joinVoice(channel);
  const room = new Room();
  await room.connect(url, token, { autoSubscribe: false, dynacast: false });
  return room;
}

/** Brom's microphone: synthetic murmur. */
async function talk(room: Room, running: () => boolean): Promise<void> {
  const source = new AudioSource(sampleRate, 1);
  const track = LocalAudioTrack.createAudioTrack("microphone", source);
  await room.localParticipant?.publishTrack(track, new TrackPublishOptions({ source: TrackSource.SOURCE_MICROPHONE }));
  let t = 0;
  while (running()) {
    const data = new Int16Array(frameSamples);
    for (let i = 0; i < frameSamples; i++, t++) {
      const s = t / sampleRate;
      // ~0.2 s syllables, pause every 2 s.
      const envelope = Math.max(0, Math.sin(2 * Math.PI * 2.5 * s)) * (s % 2 < 1.6 ? 1 : 0);
      const voice = Math.sin(2 * Math.PI * 140 * s) + 0.5 * Math.sin(2 * Math.PI * 280 * s) + 0.3 * (Math.random() - 0.5);
      data[i] = Math.round(envelope * voice * 6000);
    }
    await source.captureFrame(new AudioFrame(data, sampleRate, 1, frameSamples));
  }
}

/** Nyx's screen share: one still picture at 5 fps. */
async function share(room: Room, file: string): Promise<() => void> {
  const image = jpeg.decode(await readFile(file), { useTArray: true, formatAsRGBA: true });
  const source = new VideoSource(image.width, image.height);
  const track = LocalVideoTrack.createVideoTrack("screen", source);
  await room.localParticipant?.publishTrack(track, new TrackPublishOptions({ source: TrackSource.SOURCE_SCREENSHARE }));
  const frame = new VideoFrame(new Uint8Array(image.data), image.width, image.height, VideoBufferType.RGBA);
  const timer = setInterval(() => {
    source.captureFrame(frame);
  }, 200);
  return () => {
    clearInterval(timer);
  };
}

// --- main --------------------------------------------------------------------

async function main(): Promise<void> {
  const { values } = parseArgs({
    options: {
      server: { type: "string" },
      invite: { type: "string" },
      assets: { type: "string" },
      lang: { type: "string", default: "de" },
      screen: { type: "string", default: "wow-cenarion-enclave.jpg" },
      login: { type: "string" },
      help: { type: "boolean", short: "h" },
    },
  });
  if (values.help) {
    console.log(usage);
    return;
  }
  const server = values.server ? normalizeServer(values.server) : null;
  if (!server || !values.invite || !values.assets) throw new Error(`missing arguments\n\n${usage}`);
  if (values.lang !== "de" && values.lang !== "en") throw new Error("--lang is de or en");
  const lang: Lang = values.lang;
  const avatars = join(values.assets, "avatars");

  // Kestrel: Admin invite; others: Kestrel's invites.
  const kestrel = await enroll(server, values.invite, people.kestrel);
  await kestrel.api.setServerName(serverName);
  await kestrel.api.setServerIcon(await picture(avatars, "night-owls.png"));
  const invite = async (): Promise<string> => (await kestrel.api.createInvite("Mitglied", 1, 1)).code;
  const brom = await enroll(server, await invite(), people.brom);
  const nyx = await enroll(server, await invite(), people.nyx);
  const tamsin = await enroll(server, await invite(), people.tamsin);
  const oskar = await enroll(server, await invite(), people.oskar);
  const others = [brom, nyx, tamsin, oskar];
  const crew: Record<Who, Member> = { kestrel, brom, nyx, tamsin, oskar };
  for (const m of Object.values(crew)) {
    await m.api.setAvatar(await picture(avatars, m.person.avatar));
  }
  console.log(`accounts: ${Object.values(crew).map((m) => m.person.username).join(", ")}`);

  const channels = await createChannels(kestrel.api);
  const chat = channelNamed(channels, chatChannel);
  const key = await createChannelKey(kestrel, chat.id);
  await postAll(crew, chat.id, key, lang);
  console.log(`channels and ${String(messages[lang].length)} messages in #${chatChannel}`);

  if (values.login) {
    await mkdir(dirname(values.login), { recursive: true });
    await writeFile(values.login, `server ${server}\nusername ${people.kestrel.username}\npassword ${password}\n`);
    console.log(`Kestrel's sign-in: ${values.login}`);
  }

  // Presence heartbeat for everyone but Kestrel.
  const heartbeat = async (): Promise<void> => {
    await Promise.all(others.map((m) => m.api.setPresence("online")));
  };
  await heartbeat();
  const beat = setInterval(() => {
    heartbeat().catch((err: unknown) => {
      console.error("presence:", err);
    });
  }, 25_000);

  const voice = channelNamed(channels, voiceChannel);
  const bromRoom = await enterVoice(brom, voice.id);
  const nyxRoom = await enterVoice(nyx, voice.id);
  const rooms = [bromRoom, nyxRoom, await enterVoice(tamsin, voice.id)];
  let running = true;
  const talking = talk(bromRoom, () => running);
  const stopSharing = await share(nyxRoom, join(values.assets, "screens", values.screen));
  console.log(`Brom, Nyx (sharing ${values.screen}) and Tamsin are in ${voiceChannel}; Ctrl-C ends`);

  await new Promise<void>((resolve) => {
    process.once("SIGINT", resolve);
    process.once("SIGTERM", resolve);
  });
  running = false;
  stopSharing();
  clearInterval(beat);
  await talking;
  await Promise.all(rooms.map((r) => r.disconnect()));
}

main().then(
  () => process.exit(0),
  (err: unknown) => {
    console.error(err instanceof Error ? err.message : err);
    process.exit(1);
  },
);
