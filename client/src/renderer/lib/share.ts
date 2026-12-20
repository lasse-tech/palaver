// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Screen share profiles, codec choice and stream statistics.

import type { SentCodec, ShareCodec, ShareFps, ShareResolution } from "../../shared/bridge";

export interface Layer {
  width: number;
  height: number;
  fps: number;
  /** Bits per second. */
  bitrate: number;
}

export interface ShareProfile {
  /** Top layer. */
  top: Layer;
  /** Lower simulcast layers. */
  layers: [Layer, Layer];
  /** Content hint. */
  hint: "detail" | "motion";
}

/** Top sizes; native: the screen's own, in device pixels. */
const sizes: Record<Exclude<ShareResolution, "native">, [number, number]> = {
  "720p": [1280, 720],
  "1080p": [1920, 1080],
  "1440p": [2560, 1440],
};

/** Upper bound for the top layer, bits per second. */
const maxBitrate = 15_000_000;

/** Bits per second for size and frame rate; 0.05 bpp at 30 fps. */
function bitrate(width: number, height: number, fps: number): number {
  const bits = width * height * 30 * 0.05 * (fps / 30) ** 0.7;
  return Math.min(maxBitrate, Math.round(bits / 50_000) * 50_000);
}

function layer(width: number, height: number, fps: number): Layer {
  return { width, height, fps, bitrate: bitrate(width, height, fps) };
}

/** Layers for a share: chosen size, 360p at half rate, 540p or 720p. */
export function shareProfile(resolution: ShareResolution, fps: ShareFps): ShareProfile {
  const [width, height] =
    resolution === "native"
      ? [Math.round(screen.width * devicePixelRatio), Math.round(screen.height * devicePixelRatio)]
      : sizes[resolution];
  const middle = height <= 720 ? layer(960, 540, fps) : layer(1280, 720, fps);
  return {
    top: layer(width, height, fps),
    layers: [layer(640, 360, Math.max(10, fps / 2)), middle],
    hint: fps === 15 ? "detail" : "motion",
  };
}

/** Share audio on Linux: none, the shared window's program, or a process id. */
export type AudioChoice = "none" | "window" | number;

/** One video stream from outbound-rtp or inbound-rtp stats. */
export interface StreamLayer {
  /** Simulcast rid ("f", "h", "q"); "" for a single or SVC stream. */
  rid: string;
  width: number;
  height: number;
  fps: number;
  /** Kilobits per second since the previous reading. */
  kbps: number;
  /** Encode or decode milliseconds per frame since the previous reading. */
  codingMs: number | null;
  /** SVC mode, such as "L3T3_KEY" (sending only). */
  scalability: string;
  /** Sending only: switched off by dynacast because no receiver asks for it. */
  paused: boolean;
}

/** Quality limitation; receiver: upper layers paused because no receiver asks for them. */
export type QualityLimit = "none" | "cpu" | "bandwidth" | "other" | "receiver";
const qualityLimits: readonly QualityLimit[] = ["none", "cpu", "bandwidth", "other"];

/** Simulcast rids, top first. */
const rids = ["f", "h", "q"];

export interface StreamStats {
  sending: boolean;
  /** MIME subtype: "VP8", "VP9", "AV1". */
  codec: string;
  /** Encoder or decoder implementation name. */
  implementation: string;
  /** Coded in hardware; null: unknown. */
  hardware: boolean | null;
  /** Quality limitation reason; null when receiving. */
  limit: QualityLimit | null;
  /** Received packets lost since the previous reading; null when sending. */
  lost: number | null;
  route: Route | null;
  layers: StreamLayer[];
}

/** The ICE path the stream takes. */
export interface Route {
  /** "host" (direct), "srflx"/"prflx" (through NAT), "relay" (TURN). */
  type: string;
  /** "udp" or "tcp"; over TURN, to the relay. */
  protocol: string;
  /** Available outgoing bitrate, kbit/s; null: unknown. */
  availableKbps: number | null;
  rttMs: number | null;
}

/** The candidate pair in use and its local end. */
function route(entries: Record<string, unknown>[]): Route | null {
  const transport = entries.find((e) => e.type === "transport");
  const pair =
    entries.find((e) => e.type === "candidate-pair" && e.id === transport?.selectedCandidatePairId) ??
    entries.find((e) => e.type === "candidate-pair" && e.nominated === true && e.state === "succeeded");
  if (!pair) return null;
  const local = entries.find((e) => e.id === pair.localCandidateId);
  const available = num(pair.availableOutgoingBitrate);
  const rtt = num(pair.currentRoundTripTime);
  return {
    type: str(local?.candidateType),
    protocol: str(local?.relayProtocol) || str(local?.protocol),
    availableKbps: available > 0 ? Math.round(available / 1000) : null,
    rttMs: rtt > 0 ? Math.round(rtt * 1000) : null,
  };
}

interface Sample {
  bytes: number;
  codingTime: number;
  frames: number;
  lost: number;
  at: number;
}

const num = (v: unknown): number => (typeof v === "number" && Number.isFinite(v) ? v : 0);
const str = (v: unknown): string => (typeof v === "string" ? v : "");

/** Simulcast order, top first; layers without rid after. */
function rank(l: StreamLayer): number {
  const i = rids.indexOf(l.rid);
  return i < 0 ? rids.length : i;
}

/** The encoder's limitation, else receiver when a layer above the top sent one is paused. */
function limitOf(top: Record<string, unknown>, layers: StreamLayer[]): QualityLimit {
  const reason = qualityLimits.find((l) => l === top.qualityLimitationReason) ?? "none";
  if (reason !== "none") return reason;
  const sent = layers.find((l) => !l.paused);
  return layers.some((l) => l.paused && (!sent || rank(l) < rank(sent))) ? "receiver" : "none";
}

/** Stats reports to StreamStats; rates relative to the previous report. */
export class StreamStatsReader {
  private previous = new Map<string, Sample>();

  read(report: RTCStatsReport): StreamStats | null {
    const entries = [...report.values()] as Record<string, unknown>[];
    // Paused layers too (active false: dynacast, nobody asks for them).
    const video = entries.filter(
      (e) => (e.type === "outbound-rtp" || e.type === "inbound-rtp") && e.kind === "video",
    );
    if (video.length === 0) return null;
    const active = video.filter((e) => e.active !== false);
    // Top active layer carries the coder info.
    const first = (active.length > 0 ? active : video).reduce((a, b) => (num(b.frameWidth) > num(a.frameWidth) ? b : a));
    const sending = first.type === "outbound-rtp";
    const codecEntry = entries.find((e) => e.id === first.codecId);
    const next = new Map<string, Sample>();
    let lost = 0;
    const layers = video
      .map((o): StreamLayer => {
        const key = str(o.id);
        const paused = o.active === false;
        const sample: Sample = {
          bytes: num(sending ? o.bytesSent : o.bytesReceived),
          codingTime: num(sending ? o.totalEncodeTime : o.totalDecodeTime),
          frames: num(sending ? o.framesEncoded : o.framesDecoded),
          lost: num(o.packetsLost),
          at: num(o.timestamp),
        };
        next.set(key, sample);
        const before = this.previous.get(key);
        const seconds = before ? (sample.at - before.at) / 1000 : 0;
        const frames = before ? sample.frames - before.frames : 0;
        if (before) lost += sample.lost - before.lost;
        return {
          rid: str(o.rid),
          width: num(o.frameWidth),
          height: num(o.frameHeight),
          fps: Math.round(num(o.framesPerSecond)),
          kbps: before && seconds > 0 ? Math.round(((sample.bytes - before.bytes) * 8) / seconds / 1000) : 0,
          codingMs: before && frames > 0 ? ((sample.codingTime - before.codingTime) * 1000) / frames : null,
          scalability: str(o.scalabilityMode),
          paused,
        };
      })
      .sort((a, b) => rank(a) - rank(b) || b.width - a.width);
    this.previous = next;
    const efficient = sending ? first.powerEfficientEncoder : first.powerEfficientDecoder;
    return {
      sending,
      codec: str(codecEntry?.mimeType).replace(/^video\//, ""),
      implementation: str(sending ? first.encoderImplementation : first.decoderImplementation),
      hardware: typeof efficient === "boolean" ? efficient : null,
      limit: sending ? limitOf(first, layers) : null,
      lost: sending ? null : lost,
      route: route(entries),
      layers,
    };
  }
}

/** Current video frame as JPEG, max 1280 px wide; null without a picture. */
export async function frameOf(video: HTMLVideoElement): Promise<Blob | null> {
  if (video.videoWidth === 0 || video.videoHeight === 0) return null;
  const scale = Math.min(1, 1280 / video.videoWidth);
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(video.videoWidth * scale);
  canvas.height = Math.round(video.videoHeight * scale);
  canvas.getContext("2d")?.drawImage(video, 0, 0, canvas.width, canvas.height);
  return new Promise((resolve) => {
    canvas.toBlob(resolve, "image/jpeg", 0.85);
  });
}

/** Sent codec and H.264 High flag (preferH264High). */
export interface SentChoice {
  codec: SentCodec;
  /** H.264 High profile, hardware encoded. */
  h264High: boolean;
}

/** H.264 High profile codec. */
const isH264High = (c: RTCRtpCodec): boolean =>
  c.mimeType === "video/H264" && /profile-level-id=64/i.test(c.sdpFmtpLine ?? "");

/** Codec to send; auto: hardware H.264 High, then hardware AV1 (#77), else VP8. */
export async function sentCodec(choice: ShareCodec, capture: MediaStreamTrack): Promise<SentChoice> {
  if (choice === "h264") return { codec: "h264", h264High: await encodesInHardware(capture, isH264High) };
  if (choice !== "auto") return { codec: choice, h264High: false };
  const [h264, av1] = await Promise.all([
    encodesInHardware(capture, isH264High),
    encodesInHardware(capture, (c) => c.mimeType === "video/AV1"),
  ]);
  return h264 ? { codec: "h264", h264High: true } : { codec: av1 ? "av1" : "vp8", h264High: false };
}

/** Runs publish with addTransceiver wrapped to rank H.264 High first for track. */
export async function preferH264High<T>(track: MediaStreamTrack, publish: () => Promise<T>): Promise<T> {
  type AddTransceiver = (
    this: RTCPeerConnection,
    trackOrKind: MediaStreamTrack | string,
    init?: RTCRtpTransceiverInit,
  ) => RTCRtpTransceiver;
  const proto = RTCPeerConnection.prototype;
  const original = Object.getOwnPropertyDescriptor(proto, "addTransceiver")?.value as AddTransceiver;
  proto.addTransceiver = function (this: RTCPeerConnection, trackOrKind, init): RTCRtpTransceiver {
    const transceiver = original.call(this, trackOrKind, init);
    const codecs = trackOrKind === track ? RTCRtpReceiver.getCapabilities("video")?.codecs : undefined;
    if (codecs) {
      const rank = (c: RTCRtpCodec): number => (isH264High(c) ? 0 : 1);
      transceiver.setCodecPreferences([...codecs].sort((a, b) => rank(a) - rank(b)));
    }
    return transceiver;
  };
  try {
    return await publish();
  } finally {
    proto.addTransceiver = original;
  }
}

/** Whether a codec encodes in hardware, via a local loopback of the captured track. */
async function encodesInHardware(
  capture: MediaStreamTrack,
  match: (codec: RTCRtpCodec) => boolean,
  timeoutMs = 3000,
): Promise<boolean> {
  const codecs = RTCRtpSender.getCapabilities("video")?.codecs.filter(match) ?? [];
  if (codecs.length === 0) return false;
  const track = capture.clone();
  const send = new RTCPeerConnection();
  const receive = new RTCPeerConnection();
  try {
    send.onicecandidate = (e): void => {
      if (e.candidate) void receive.addIceCandidate(e.candidate);
    };
    receive.onicecandidate = (e): void => {
      if (e.candidate) void send.addIceCandidate(e.candidate);
    };
    send.addTransceiver(track, { direction: "sendonly" }).setCodecPreferences(codecs);
    await send.setLocalDescription();
    if (!send.localDescription) return false;
    await receive.setRemoteDescription(send.localDescription);
    await receive.setLocalDescription();
    if (!receive.localDescription) return false;
    await send.setRemoteDescription(receive.localDescription);
    const until = Date.now() + timeoutMs;
    while (Date.now() < until) {
      await new Promise((resolve) => setTimeout(resolve, 100));
      const entries = [...(await send.getStats()).values()] as Record<string, unknown>[];
      const sent = entries.find((e) => e.type === "outbound-rtp" && num(e.framesEncoded) > 0);
      if (typeof sent?.powerEfficientEncoder === "boolean") return sent.powerEfficientEncoder;
    }
    return false;
  } catch {
    return false;
  } finally {
    send.close();
    receive.close();
    track.stop();
  }
}

/** Whether a codec uses simulcast (VP8, H.264). */
export function simulcasts(codec: SentCodec): boolean {
  return codec === "vp8" || codec === "h264";
}
