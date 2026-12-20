// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Minimal D-Bus session bus client (Linux): method calls and signals; one connection per Bus.
// Little-endian only; big-endian messages are dropped.

import net from "node:net";

/** A value in a variant: its D-Bus signature and the value itself. */
export interface Variant {
  sig: string;
  value: unknown;
}

/** A signal the bus delivered: body values in signature order, variants unwrapped. */
export interface Signal {
  /** Unique name of the sending connection (":1.42"), as the bus stamped it. */
  sender: string;
  path: string;
  iface: string;
  member: string;
  body: unknown[];
}

export interface Call {
  destination: string;
  path: string;
  iface: string;
  member: string;
  signature?: string;
  body?: unknown[];
}

type Type =
  | { code: "a"; elem: Type }
  | { code: "("; fields: Type[] }
  | { code: "{"; key: Type; value: Type }
  | { code: string };

/** Parses a signature into its complete types. */
function parseSig(sig: string): Type[] {
  let i = 0;
  const one = (): Type => {
    const c = sig[i++];
    if (c === "a") {
      if (sig[i] === "{") {
        i++;
        const key = one();
        const value = one();
        if (sig[i++] !== "}") throw new Error(`bad signature ${sig}`);
        return { code: "a", elem: { code: "{", key, value } };
      }
      return { code: "a", elem: one() };
    }
    if (c === "(") {
      const fields: Type[] = [];
      while (sig[i] !== ")") {
        if (i >= sig.length) throw new Error(`bad signature ${sig}`);
        fields.push(one());
      }
      i++;
      // Empty structs are invalid (and would never advance a reader).
      if (fields.length === 0) throw new Error(`bad signature ${sig}`);
      return { code: "(", fields };
    }
    if (c === undefined || !"ybnqiuxtsogvh".includes(c)) throw new Error(`bad signature ${sig}`);
    return { code: c };
  };
  const types: Type[] = [];
  while (i < sig.length) types.push(one());
  return types;
}

function alignOf(t: Type): number {
  switch (t.code) {
    case "y":
    case "g":
    case "v":
      return 1;
    case "n":
    case "q":
      return 2;
    case "x":
    case "t":
    case "(":
    case "{":
      return 8;
    default:
      return 4;
  }
}

class Writer {
  buf = Buffer.alloc(256);
  len = 0;

  private room(n: number): void {
    if (this.len + n <= this.buf.length) return;
    const next = Buffer.alloc(Math.max(this.buf.length * 2, this.len + n));
    this.buf.copy(next, 0, 0, this.len);
    this.buf = next;
  }

  align(n: number): void {
    const pad = (n - (this.len % n)) % n;
    this.room(pad);
    this.buf.fill(0, this.len, this.len + pad);
    this.len += pad;
  }

  u8(v: number): void {
    this.room(1);
    this.buf.writeUInt8(v, this.len++);
  }

  u32(v: number): void {
    this.align(4);
    this.room(4);
    this.buf.writeUInt32LE(v, this.len);
    this.len += 4;
  }

  bytes(b: Buffer): void {
    this.room(b.length);
    b.copy(this.buf, this.len);
    this.len += b.length;
  }

  value(t: Type, v: unknown): void {
    switch (t.code) {
      case "y":
        this.u8(Number(v));
        return;
      case "b":
        this.u32(v ? 1 : 0);
        return;
      case "n":
      case "q":
        this.align(2);
        this.room(2);
        if (t.code === "n") this.buf.writeInt16LE(Number(v), this.len);
        else this.buf.writeUInt16LE(Number(v), this.len);
        this.len += 2;
        return;
      case "i":
        this.align(4);
        this.room(4);
        this.buf.writeInt32LE(Number(v), this.len);
        this.len += 4;
        return;
      case "u":
      case "h":
        this.u32(Number(v));
        return;
      case "x":
      case "t":
        this.align(8);
        this.room(8);
        if (t.code === "x") this.buf.writeBigInt64LE(BigInt(v as number | bigint), this.len);
        else this.buf.writeBigUInt64LE(BigInt(v as number | bigint), this.len);
        this.len += 8;
        return;
      case "s":
      case "o": {
        const b = Buffer.from(String(v), "utf8");
        this.u32(b.length);
        this.bytes(b);
        this.u8(0);
        return;
      }
      case "g": {
        const b = Buffer.from(String(v), "ascii");
        this.u8(b.length);
        this.bytes(b);
        this.u8(0);
        return;
      }
      case "v": {
        const { sig, value } = v as Variant;
        const [inner] = parseSig(sig);
        if (!inner) throw new Error("empty variant");
        this.value({ code: "g" }, sig);
        this.value(inner, value);
        return;
      }
      case "(": {
        const fields = (t as { fields: Type[] }).fields;
        const values = v as unknown[];
        this.align(8);
        fields.forEach((f, i) => {
          this.value(f, values[i]);
        });
        return;
      }
      case "a": {
        const elem = (t as { elem: Type }).elem;
        this.u32(0);
        const at = this.len - 4;
        this.align(alignOf(elem));
        const start = this.len;
        if (elem.code === "{") {
          const { key, value } = elem as { key: Type; value: Type };
          for (const [k, val] of Object.entries(v as Record<string, unknown>)) {
            this.align(8);
            this.value(key, k);
            this.value(value, val);
          }
        } else {
          for (const item of v as unknown[]) this.value(elem, item);
        }
        this.buf.writeUInt32LE(this.len - start, at);
        return;
      }
      default:
        throw new Error(`cannot write ${t.code}`);
    }
  }
}

class Reader {
  pos = 0;

  constructor(
    private readonly buf: Buffer,
    private readonly base = 0,
  ) {}

  align(n: number): void {
    const rel = this.pos - this.base;
    this.pos += (n - (rel % n)) % n;
  }

  u32(): number {
    this.align(4);
    const v = this.buf.readUInt32LE(this.pos);
    this.pos += 4;
    return v;
  }

  value(t: Type): unknown {
    switch (t.code) {
      case "y":
        return this.buf.readUInt8(this.pos++);
      case "b":
        return this.u32() !== 0;
      case "n":
      case "q": {
        this.align(2);
        const v = t.code === "n" ? this.buf.readInt16LE(this.pos) : this.buf.readUInt16LE(this.pos);
        this.pos += 2;
        return v;
      }
      case "i": {
        this.align(4);
        const v = this.buf.readInt32LE(this.pos);
        this.pos += 4;
        return v;
      }
      case "u":
      case "h":
        return this.u32();
      case "x":
      case "t": {
        this.align(8);
        const v = t.code === "x" ? this.buf.readBigInt64LE(this.pos) : this.buf.readBigUInt64LE(this.pos);
        this.pos += 8;
        return v;
      }
      case "s":
      case "o": {
        const n = this.u32();
        const v = this.buf.toString("utf8", this.pos, this.pos + n);
        this.pos += n + 1;
        return v;
      }
      case "g": {
        const n = this.buf.readUInt8(this.pos++);
        const v = this.buf.toString("ascii", this.pos, this.pos + n);
        this.pos += n + 1;
        return v;
      }
      case "v": {
        const [inner] = parseSig(this.value({ code: "g" }) as string);
        if (!inner) throw new Error("empty variant");
        return this.value(inner);
      }
      case "(":
        this.align(8);
        return (t as { fields: Type[] }).fields.map((f) => this.value(f));
      case "a": {
        const elem = (t as { elem: Type }).elem;
        const n = this.u32();
        this.align(alignOf(elem));
        const end = this.pos + n;
        if (end > this.buf.length) throw new Error("array beyond the message");
        if (elem.code === "{") {
          const { key, value } = elem as { key: Type; value: Type };
          const out: Record<string, unknown> = {};
          while (this.pos < end) {
            this.align(8);
            const k = this.value(key);
            out[String(k)] = this.value(value);
          }
          return out;
        }
        const out: unknown[] = [];
        while (this.pos < end) out.push(this.value(elem));
        return out;
      }
      default:
        throw new Error(`cannot read ${t.code}`);
    }
  }
}

const enum Kind {
  MethodCall = 1,
  MethodReturn = 2,
  Error = 3,
  Signal = 4,
}

const enum Field {
  Path = 1,
  Interface = 2,
  Member = 3,
  ErrorName = 4,
  ReplySerial = 5,
  Destination = 6,
  Sender = 7,
  Signature = 8,
}

const text = (v: unknown): string => (typeof v === "string" ? v : "");

/** Largest message the D-Bus specification allows (128 MiB). */
const maxMessage = 128 << 20;

interface Message {
  kind: Kind;
  fields: Map<number, unknown>;
  body: unknown[];
}

/** The socket path in DBUS_SESSION_BUS_ADDRESS (unix:path= or unix:abstract=). */
function busPath(): string | null {
  for (const addr of (process.env.DBUS_SESSION_BUS_ADDRESS ?? "").split(";")) {
    const m = /^unix:(.*)$/.exec(addr);
    if (!m?.[1]) continue;
    const kv = new Map(m[1].split(",").map((p) => p.split("=", 2) as [string, string]));
    const unescape = (s: string): string => decodeURIComponent(s);
    const path = kv.get("path");
    if (path) return unescape(path);
    const abstract = kv.get("abstract");
    if (abstract) return `\0${unescape(abstract)}`;
  }
  const uid = process.getuid?.();
  return uid === undefined ? null : `/run/user/${String(uid)}/bus`;
}

export class Bus {
  /** The connection's unique name (":1.42"). */
  name = "";
  private serial = 0;
  private readonly pending = new Map<number, { resolve: (body: unknown[]) => void; reject: (err: Error) => void }>();
  private readonly listeners = new Set<(s: Signal) => void>();
  private readonly closers = new Set<() => void>();
  private data: Buffer = Buffer.alloc(0);
  closed = false;

  private constructor(private readonly socket: net.Socket) {}

  /** Connects to the session bus and says Hello. */
  static async connect(): Promise<Bus> {
    const path = busPath();
    if (!path) throw new Error("no session bus");
    const socket = await new Promise<net.Socket>((resolve, reject) => {
      const s = net.createConnection(path, () => {
        s.off("error", reject);
        resolve(s);
      });
      s.once("error", reject);
    });
    try {
      await authenticate(socket);
    } catch (err) {
      socket.destroy();
      throw err;
    }
    const bus = new Bus(socket);
    socket.on("data", (chunk: Buffer) => {
      bus.receive(chunk);
    });
    socket.on("close", () => {
      bus.shutDown();
    });
    socket.on("error", () => {
      bus.shutDown();
    });
    const [name] = await bus.call({
      destination: "org.freedesktop.DBus",
      path: "/org/freedesktop/DBus",
      iface: "org.freedesktop.DBus",
      member: "Hello",
    });
    bus.name = String(name);
    return bus;
  }

  /** Calls a method; resolves with the reply's body, rejects with a D-Bus error. */
  call(c: Call): Promise<unknown[]> {
    if (this.closed) return Promise.reject(new Error("D-Bus connection closed"));
    const serial = ++this.serial;
    const fields: [number, Variant][] = [
      [Field.Path, { sig: "o", value: c.path }],
      [Field.Interface, { sig: "s", value: c.iface }],
      [Field.Member, { sig: "s", value: c.member }],
      [Field.Destination, { sig: "s", value: c.destination }],
    ];
    const body = new Writer();
    if (c.signature) {
      fields.push([Field.Signature, { sig: "g", value: c.signature }]);
      const types = parseSig(c.signature);
      types.forEach((t, i) => {
        body.value(t, c.body?.[i]);
      });
    }
    const head = new Writer();
    head.bytes(Buffer.from("l"));
    head.u8(Kind.MethodCall);
    head.u8(0);
    head.u8(1);
    head.u32(body.len);
    head.u32(serial);
    head.value({ code: "a", elem: { code: "(", fields: [{ code: "y" }, { code: "v" }] } }, fields);
    head.align(8);
    return new Promise((resolve, reject) => {
      this.pending.set(serial, { resolve, reject });
      this.socket.write(Buffer.concat([head.buf.subarray(0, head.len), body.buf.subarray(0, body.len)]));
    });
  }

  /** Listens for signals matching AddMatch rules; returns the unsubscribe. */
  onSignal(listener: (s: Signal) => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  /** Called once when the connection is gone. */
  onClose(closer: () => void): void {
    this.closers.add(closer);
  }

  /** Asks the bus to deliver signals that match a rule ("type='signal',interface=…"). */
  async addMatch(rule: string): Promise<void> {
    await this.call({
      destination: "org.freedesktop.DBus",
      path: "/org/freedesktop/DBus",
      iface: "org.freedesktop.DBus",
      member: "AddMatch",
      signature: "s",
      body: [rule],
    });
  }

  close(): void {
    this.socket.destroy();
    this.shutDown();
  }

  private shutDown(): void {
    if (this.closed) return;
    this.closed = true;
    for (const p of this.pending.values()) p.reject(new Error("D-Bus connection closed"));
    this.pending.clear();
    for (const c of this.closers) c();
  }

  private receive(chunk: Buffer): void {
    this.data = this.data.length ? Buffer.concat([this.data, chunk]) : chunk;
    while (this.data.length >= 16) {
      const bodyLen = this.data.readUInt32LE(4);
      const fieldsLen = this.data.readUInt32LE(12);
      const bodyAt = 16 + fieldsLen + ((8 - (fieldsLen % 8)) % 8);
      const total = bodyAt + bodyLen;
      // The specification's maximum; anything larger is a broken bus.
      if (total > maxMessage) {
        this.close();
        return;
      }
      if (this.data.length < total) return;
      const raw = this.data.subarray(0, total);
      this.data = this.data.subarray(total);
      if (raw[0] !== 0x6c) continue; // "l": little-endian only
      let msg: Message;
      try {
        msg = parse(raw, bodyAt);
      } catch (err) {
        console.warn("D-Bus message", err);
        continue;
      }
      this.dispatch(msg);
    }
  }

  private dispatch(msg: Message): void {
    if (msg.kind === Kind.MethodReturn || msg.kind === Kind.Error) {
      const serial = msg.fields.get(Field.ReplySerial) as number | undefined;
      const p = serial === undefined ? undefined : this.pending.get(serial);
      if (!p || serial === undefined) return;
      this.pending.delete(serial);
      if (msg.kind === Kind.MethodReturn) p.resolve(msg.body);
      else p.reject(new Error(`${text(msg.fields.get(Field.ErrorName))}: ${text(msg.body[0])}`));
      return;
    }
    if (msg.kind !== Kind.Signal) return;
    const s: Signal = {
      sender: text(msg.fields.get(Field.Sender)),
      path: text(msg.fields.get(Field.Path)),
      iface: text(msg.fields.get(Field.Interface)),
      member: text(msg.fields.get(Field.Member)),
      body: msg.body,
    };
    for (const l of this.listeners) l(s);
  }
}

function parse(raw: Buffer, bodyAt: number): Message {
  const head = new Reader(raw);
  head.pos = 12;
  const list = head.value({ code: "a", elem: { code: "(", fields: [{ code: "y" }, { code: "v" }] } }) as [
    number,
    unknown,
  ][];
  const fields = new Map(list);
  const sig = fields.get(Field.Signature) as string | undefined;
  const body = new Reader(raw, bodyAt);
  body.pos = bodyAt;
  return { kind: raw.readUInt8(1), fields, body: sig ? parseSig(sig).map((t) => body.value(t)) : [] };
}

/** SASL EXTERNAL with the process's uid, then BEGIN. */
function authenticate(socket: net.Socket): Promise<void> {
  return new Promise((resolve, reject) => {
    let text = "";
    const timer = setTimeout(() => {
      done(new Error("D-Bus authentication timed out"));
    }, 3000);
    const done = (err?: Error): void => {
      clearTimeout(timer);
      socket.off("data", onData);
      if (err) reject(err);
      else resolve();
    };
    const onData = (chunk: Buffer): void => {
      text += chunk.toString("ascii");
      const end = text.indexOf("\r\n");
      if (end < 0) return;
      if (!text.startsWith("OK ")) {
        done(new Error(`D-Bus authentication: ${text.slice(0, end)}`));
        return;
      }
      socket.write("BEGIN\r\n");
      done();
    };
    socket.on("data", onData);
    const uid = Buffer.from(String(process.getuid?.() ?? 0), "ascii").toString("hex");
    socket.write(`\0AUTH EXTERNAL ${uid}\r\n`);
  });
}
