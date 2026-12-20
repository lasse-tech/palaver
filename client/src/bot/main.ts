// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// palaver-bot: posts Markdown from stdin to a channel as a member account; E2EE via lib/e2ee.ts.

import { scrypt as scryptCallback } from "node:crypto";
import { chmod, mkdir, readFile, writeFile } from "node:fs/promises";
import { homedir } from "node:os";
import { dirname, join } from "node:path";
import { parseArgs } from "node:util";

import { backupKeysText, prepareKeys, register, signIn } from "../renderer/lib/account";
import { Api, ApiError, type Channel, normalizeServer } from "../renderer/lib/api";
import {
  encryptSignedMessage,
  fromBase64,
  type Identity,
  identityFromPkcs8,
  openChannelKey,
  signerFor,
  signIdentityBinding,
  toBase64,
  verifyKeySlot,
} from "../renderer/lib/e2ee";
import { splitMarkdown } from "./split";

/** Characters per message (composer limit 4000). */
const partMax = 3900;
/** Max stdin length. */
const inputMax = 60_000;

const usage = `palaver-bot – post Markdown to a Palaver channel as a bot account

  palaver-bot register --server URL --invite CODE [--username bote] [--name Bote] [--accept-privacy]
      create the bot account; password and backup keys stay in the config directory
  palaver-bot channel NAME
      set the channel posts go to (the bot must see it and may send there)
  palaver-bot post [--channel NAME] < result.md
      post Markdown from stdin, split into parts if long
  palaver-bot status
      show account, channel and whether the channel key is there

Config: ${configDir()}/config.json (mode 600)`;

// --- files ---------------------------------------------------------------

function configDir(): string {
  return join(process.env.XDG_CONFIG_HOME ?? join(homedir(), ".config"), "palaver-bot");
}

function stateFile(): string {
  return join(process.env.XDG_STATE_HOME ?? join(homedir(), ".local", "state"), "palaver-bot", "session.json");
}

/** Members' signing keys as first seen, per server (docs/e2ee.md, "Pinning"). */
function pinFile(): string {
  return join(dirname(stateFile()), "signing-keys.json");
}

interface Config {
  server: string;
  username: string;
  /** Random, generated at registration; stays local. */
  password: string;
  /** Default channel. */
  channel: string | null;
}

/** Cached session. */
interface Session {
  server: string;
  username: string;
  token: string;
  userId: number;
  /** Unlocked identity key (PKCS#8, base64). */
  identity: string;
}

/** Writes an owner-only file in an owner-only directory. */
async function writePrivate(path: string, content: string): Promise<void> {
  await mkdir(dirname(path), { recursive: true, mode: 0o700 });
  await chmod(dirname(path), 0o700);
  await writeFile(path, content, { mode: 0o600 });
  await chmod(path, 0o600);
}

async function readJson(path: string): Promise<unknown> {
  try {
    return JSON.parse(await readFile(path, "utf8"));
  } catch (err) {
    if ((err as NodeJS.ErrnoException).code === "ENOENT") return null;
    throw err;
  }
}

async function loadConfig(): Promise<Config> {
  const config = (await readJson(join(configDir(), "config.json"))) as Config | null;
  if (!config) throw new Error(`not registered yet: palaver-bot register (${configDir()})`);
  return config;
}

function saveConfig(config: Config): Promise<void> {
  return writePrivate(join(configDir(), "config.json"), `${JSON.stringify(config, null, 2)}\n`);
}

// --- signing in ----------------------------------------------------------

/** scrypt (docs/e2ee.md) for lib/e2ee.ts. */
function scrypt(password: string, salt: Uint8Array): Promise<Uint8Array> {
  return new Promise((resolve, reject) => {
    scryptCallback(
      password.normalize("NFKC"),
      salt,
      32,
      { N: 2 ** 17, r: 8, p: 1, maxmem: 256 * 1024 * 1024 },
      (err, key) => {
        if (err) reject(err);
        else resolve(new Uint8Array(key));
      },
    );
  });
}
// Bridge stub: window.palaver.scrypt for lib/e2ee.ts.
Object.assign(globalThis, { window: { palaver: { scrypt } } });

interface Bot {
  api: Api;
  userId: number;
  identity: Identity;
}

/** Cached session if still valid, else a fresh login. */
async function connect(config: Config): Promise<Bot> {
  const cached = (await readJson(stateFile())) as Session | null;
  if (cached?.server === config.server && cached.username === config.username) {
    const api = new Api(config.server, cached.token);
    try {
      const me = await api.me();
      const identity = await identityFromPkcs8(fromBase64(cached.identity));
      // Accounts from before version 3 publish it now.
      await publishBinding(api, me.user.id, identity);
      return { api, userId: me.user.id, identity };
    } catch (err) {
      if (!(err instanceof ApiError && err.status === 401)) throw err;
    }
  }
  const signed = await signIn(config.server, config.username, config.password);
  if (!signed.identity) throw new Error("the account has no keys");
  const { user } = await signed.api.me();
  const session: Session = {
    server: config.server,
    username: config.username,
    token: signed.token,
    userId: user.id,
    identity: toBase64(signed.identity.pkcs8),
  };
  await writePrivate(stateFile(), JSON.stringify(session));
  await publishBinding(signed.api, user.id, signed.identity);
  return { api: signed.api, userId: user.id, identity: signed.identity };
}

// --- channels ------------------------------------------------------------

/** Named text channel the bot may post in; never landing or direct. */
async function findChannel(api: Api, name: string): Promise<Channel> {
  const wanted = name.replace(/^#/, "").toLowerCase();
  const channel = (await api.channels()).find(
    (c) => c.kind === "text" && !c.direct && c.name.toLowerCase() === wanted,
  );
  if (!channel) throw new Error(`no text channel "${name}" visible to the bot`);
  // Landing channel: not encrypted.
  if (channel.landing) throw new Error(`"${channel.name}" is the landing channel, which is not encrypted`);
  if (!channel.permissions?.includes("send_messages")) throw new Error(`the bot may not send in "${channel.name}"`);
  return channel;
}

/** Members' signing keys, pinned on first sight; a changed key counts as none. */
async function signingKeys(bot: Bot): Promise<Map<number, Uint8Array<ArrayBuffer>>> {
  const all = ((await readJson(pinFile())) ?? {}) as Record<string, Record<string, string>>;
  const pins = all[bot.api.server] ?? {};
  const out = new Map<number, Uint8Array<ArrayBuffer>>();
  for (const k of await bot.api.signingKeys()) {
    const pinned = pins[String(k.user_id)];
    if (pinned === undefined) pins[String(k.user_id)] = k.signing_key;
    if (pinned === undefined || pinned === k.signing_key) out.set(k.user_id, fromBase64(k.signing_key));
  }
  await writePrivate(pinFile(), JSON.stringify({ ...all, [bot.api.server]: pins }));
  return out;
}

/** Newest channel key sealed to the bot whose slot a member signed (servers before version 3: the newest); null if none. */
async function channelKey(bot: Bot, channel: number): Promise<{ version: number; key: CryptoKey } | null> {
  const slots = await bot.api.channelKeys(channel);
  const v3 = slots.some((s) => s.signature !== undefined);
  const signers = v3 ? await signingKeys(bot) : new Map<number, Uint8Array<ArrayBuffer>>();
  let best: { version: number; key: CryptoKey } | null = null;
  for (const s of slots) {
    if (best && s.version <= best.version) continue;
    const bytes = fromBase64(s.sealed);
    if (v3) {
      const signer = s.sealed_by == null ? undefined : signers.get(s.sealed_by);
      const signed =
        signer !== undefined &&
        typeof s.signature === "string" &&
        (await verifyKeySlot(signer, channel, s.version, bot.userId, bot.identity.publicKey, bytes, fromBase64(s.signature)));
      if (!signed) continue;
    }
    try {
      best = { version: s.version, key: await openChannelKey(bytes, bot.identity, channel, s.version) };
    } catch {
      // Unopenable slot: skip.
    }
  }
  return best;
}

/** Publishes the signature over the bot's X25519 key (version 3); once, later calls change nothing. */
async function publishBinding(api: Api, userId: number, identity: Identity): Promise<void> {
  const binding = await signIdentityBinding(await signerFor(identity), userId, identity.publicKey);
  try {
    await api.setIdentityBinding(toBase64(binding));
  } catch (err) {
    // Servers before version 3: no such route.
    if (!(err instanceof ApiError && (err.status === 404 || err.status === 405))) throw err;
  }
}

const noKey =
  "the bot has no key for this channel yet: a member with access has to open it in Palaver once, " +
  "their app then hands the key to the bot";

// --- commands --------------------------------------------------------------

async function registerBot(values: Record<string, string | boolean | undefined>): Promise<void> {
  const server = typeof values.server === "string" ? normalizeServer(values.server) : null;
  const invite = typeof values.invite === "string" ? values.invite.trim() : null;
  if (!server || !invite) throw new Error("register needs --server and --invite");
  if (await readJson(join(configDir(), "config.json"))) {
    throw new Error(`already registered (${configDir()}/config.json)`);
  }
  const username = typeof values.username === "string" ? values.username : "bote";
  const displayName = typeof values.name === "string" ? values.name : "Bote";
  const password = toBase64(globalThis.crypto.getRandomValues(new Uint8Array(32)));

  const keys = await prepareKeys(password);
  const res = await register(server, invite, username, displayName, keys, values["accept-privacy"] === true);
  await saveConfig({ server, username, password, channel: null });
  await writePrivate(
    join(configDir(), "backup-keys.txt"),
    backupKeysText(username, server, keys.backupKeys, "Palaver backup keys"),
  );
  const api = new Api(server, res.token);
  // Publish the signing key and the signature over the X25519 key.
  await api.setSigningKey(toBase64((await signerFor(keys.identity)).publicKey));
  await publishBinding(api, res.user.id, keys.identity);
  await writePrivate(
    stateFile(),
    JSON.stringify({ server, username, token: res.token, userId: res.user.id, identity: toBase64(keys.identity.pkcs8) }),
  );
  console.log(`registered ${username} (id ${String(res.user.id)}) on ${server}`);
  console.log(`config and backup keys: ${configDir()}`);
}

async function setChannel(name: string | undefined): Promise<void> {
  if (!name) throw new Error("channel needs a name");
  const config = await loadConfig();
  const bot = await connect(config);
  const channel = await findChannel(bot.api, name);
  await saveConfig({ ...config, channel: channel.name });
  const key = await channelKey(bot, channel.id);
  console.log(`posts go to #${channel.name}`);
  if (!key) console.log(`note: ${noKey}`);
}

async function readStdin(): Promise<string> {
  const chunks: Buffer[] = [];
  for await (const chunk of process.stdin) chunks.push(chunk as Buffer);
  return Buffer.concat(chunks).toString("utf8");
}

async function post(channelName: string | undefined): Promise<void> {
  const config = await loadConfig();
  const name = channelName ?? config.channel;
  if (!name) throw new Error("no channel: palaver-bot channel NAME");
  if (process.stdin.isTTY) throw new Error("post reads the Markdown from stdin");
  const text = await readStdin();
  if (text.length > inputMax) throw new Error(`longer than ${String(inputMax)} characters`);
  const parts = splitMarkdown(text, partMax);
  if (parts.length === 0) throw new Error("nothing to post");

  const bot = await connect(config);
  const channel = await findChannel(bot.api, name);
  const key = await channelKey(bot, channel.id);
  if (!key) throw new Error(noKey);
  const signer = await signerFor(bot.identity);
  for (const part of parts) {
    const body = await encryptSignedMessage(key.key, channel.id, bot.userId, key.version, part, signer);
    try {
      await bot.api.postMessage(channel.id, { key_version: key.version, body: toBase64(body) });
    } catch (err) {
      if (err instanceof ApiError && err.code === "key_version_stale") {
        throw new Error(`the channel key was renewed; ${noKey}`, { cause: err });
      }
      throw err;
    }
  }
  console.log(`posted ${String(parts.length)} message(s) to #${channel.name}`);
}

async function status(): Promise<void> {
  const config = await loadConfig();
  const bot = await connect(config);
  console.log(`${config.username} (id ${String(bot.userId)}) on ${config.server}`);
  const visible = (await bot.api.channels()).filter((c) => !c.direct).map((c) => `#${c.name}`);
  console.log(`sees: ${visible.join(", ") || "nothing"}`);
  if (!config.channel) {
    console.log("channel: not set (palaver-bot channel NAME)");
    return;
  }
  const channel = await findChannel(bot.api, config.channel);
  const key = await channelKey(bot, channel.id);
  console.log(`channel: #${channel.name}, key ${key ? `version ${String(key.version)}` : "missing"}`);
}

async function main(): Promise<void> {
  const { positionals, values } = parseArgs({
    allowPositionals: true,
    options: {
      server: { type: "string" },
      invite: { type: "string" },
      username: { type: "string" },
      name: { type: "string" },
      channel: { type: "string" },
      "accept-privacy": { type: "boolean" },
      help: { type: "boolean", short: "h" },
    },
  });
  const [command, arg] = positionals;
  if (values.help || !command) {
    console.log(usage);
    return;
  }
  switch (command) {
    case "register":
      await registerBot(values);
      break;
    case "channel":
      await setChannel(arg);
      break;
    case "post":
      await post(values.channel);
      break;
    case "status":
      await status();
      break;
    default:
      throw new Error(`unknown command "${command}"\n\n${usage}`);
  }
}

main().catch((err: unknown) => {
  const message = err instanceof ApiError ? `server: ${err.code} (HTTP ${String(err.status)})` : String(err instanceof Error ? err.message : err);
  console.error(`palaver-bot: ${message}`);
  process.exit(1);
});
