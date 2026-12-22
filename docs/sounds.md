# Sounds

Palaver plays short sounds for events in voice and chat. Admins upload them
in the server dialog (tab "Klänge"); the server stores them and every client
fetches them from there. Sounds are English only: one file per event.

## File format

The server checks on upload that the file is Ogg Opus, mono, at most 4 s
long and at most 128 KiB, and rejects anything else. Loudness, the start
and end, and the tags are not checked; they are what makes the sounds fit
together.

| | Requirement |
|---|---|
| Codec and container | Opus in Ogg (`.opus`, `audio/ogg; codecs=opus`) — checked |
| Channels | mono — checked |
| Length | at most 4 s (spoken announcements rather 2–3 s) — checked |
| Size | at most 128 KiB — checked |
| Sample rate | 48 kHz |
| Bitrate | 48 kbit/s VBR (32 kbit/s is fine too) |
| Loudness | −18 LUFS integrated (±0.5), true peak ≤ −1 dBTP, measured on the encoded file, so all sounds are equally loud and never louder than the voices in a channel |
| Start and end | no silence at the start (at most 20 ms), a 10 ms fade-out at the end |
| Metadata | no comments in OpusTags (no title, cover or `encoder` tag; the vendor string stays, RFC 7845) |

### Making a file

A single `loudnorm` pass does not reach −18 LUFS on clips this short (it
ends up around −20.5), and its linear two-pass mode gives up on speech
with high peaks. And ffmpeg's Ogg muxer always writes an `encoder` comment,
even with `-map_metadata -1` and `-fflags +bitexact`. What works (#43):

1. Measure the loudness of the source (`ffmpeg -af ebur128=peak=true`).
2. Apply the gain to −18 LUFS, trim the start and fade out the last 10 ms
   whatever the length, and limit the true peak by resampling to 192 kHz
   for the limiter (there the sample peak matches the true peak):

   ```
   ffmpeg -i input.wav -af "silenceremove=start_periods=1:start_threshold=-50dB,\
   volume=<gain>dB,aresample=192000,alimiter=limit=-1.2dB:level=disabled,aresample=48000,\
   areverse,afade=t=in:d=0.01,areverse" -ac 1 -ar 48000 -c:a pcm_s16le step.wav
   ```
3. Encode without comments: `opusenc --bitrate 48 --vbr --discard-comments step.wav sound.opus`
   (opus-tools), or rewrite the OpusTags packet without comments.
4. Measure the encoded file again and repeat steps 2–3 with the difference,
   at most twice. The result is −17.9 to −18.1 LUFS with a true peak of
   −1.3 dBTP or lower.

## Events and file names

| File | When it plays (for the user who hears it) |
|---|---|
| `voice-join.opus` | you enter a voice channel: it starts at once and plays while connecting, and the microphone opens only once it has ended, as opening it reroutes a phone's output and cut the sound off (not when moved into the AFK channel) |
| `voice-leave.opus` | you leave it: your microphone goes silent and the others inaudible at once, but the call is disconnected only once the sound has ended, as that closes the microphone and Chromium reopens its output streams (mixed for echo cancellation while it is open), which cut the sound off on HDMI outputs and phones |
| `member-join.opus` | someone else joins your voice channel |
| `member-leave.opus` | someone else leaves it |
| `mute.opus` | you turn your microphone off |
| `unmute.opus` | you turn it on |
| `deafen.opus` | you turn the sound off |
| `undeafen.opus` | you turn it on |
| `ptt-on.opus` | you press the push-to-talk key (a short click, no speech) |
| `ptt-off.opus` | you release it (a short click, no speech) |
| `share-start.opus` | you start sharing your screen (once the share is set up, a program's sound included) |
| `share-stop.opus` | you stop sharing it |
| `share-leave.opus` | you leave the voice channel while you share your screen (instead of `voice-leave` and `share-stop`; without it, `voice-leave` plays) |
| `stream-start.opus` | someone else in your voice channel starts sharing their screen |
| `stream-stop.opus` | their share stops (not when they leave the channel with it: then `member-leave` plays) |
| `message.opus` | a new message arrives that notifies you |
| `mention.opus` | you are mentioned or sent a direct message |
| `disconnected.opus` | the connection to the voice channel is lost |
| `reconnected.opus` | it is back |
| `server-connected.opus` | Palaver connects to the server (at the start, and again after a loss) |
| `server-disconnected.opus` | the connection to the server is lost |
| `call-ring.opus` | a 1:1 call rings for you; repeats until answered, declined or 30 s are over |
| `call-dial.opus` | your 1:1 call rings at the other end (ringback); repeats likewise |
| `terminated.opus` | the desktop app quits, or you sign out on the web and on Android (it waits for the sound, at most 4.5 s; a call is left only after it, as closing the microphone can switch the output and cut the sound off) |

An event without an uploaded sound stays silent. Each user can turn sounds
off, set their volume and switch single events off (settings, tab Klänge;
kept per device); sounds play on the chosen output device.

## Playback

Sounds are started once and play on their own, whatever the app does
meanwhile:

- **Linux and macOS (desktop app):** the system's player plays them as a
  stream of its own, as a music player would: `paplay` (PulseAudio, or
  PipeWire's pulse server) and `afplay`. The app decodes each sound once and
  keeps it as WAV in its data directory (`sounds/`), with 0.1 s of silence
  before and 0.15 s after it: a stream that starts while a call sets up its
  own streams lost its first 30 ms (PipeWire 1.0.5, Linux Mint). A chosen
  output device is found by its name (`pactl`); afplay knows only the
  system's output, so with another device chosen on macOS the app plays the
  sound itself. So does it where the system's player is missing or fails.
- **Windows and the web:** one Web Audio context that keeps running, the
  sounds decoded ahead. Windows has no player for this on board.
- **Keeping the output awake (all desktop platforms, the web):** that
  context runs while the app does, on the chosen output device, and plays
  silence where the system's player plays the sounds. An idle device is
  suspended (PipeWire/PulseAudio after 5 s) and needs a moment to wake up
  when a sound starts it again; the start of the sound is lost meanwhile.
  How long depends on the device, not on the computer: a Bluetooth speaker
  (Soundcore Motion+, aptX, PipeWire 1.0.5) reported its stream running
  after 60 ms but lost the first 0.9 s. No silence before a sound is long
  enough for every device; a stream that stays open, as in any voice chat
  app, is. The price is that the device does not suspend while Palaver
  runs (a Bluetooth speaker does not switch itself off). The first sound
  after the app's start can still lose its start on such a device if the
  server connects before the device is awake.
- **Android:** one `<audio>` element per sound, which follows the phone's
  audio route when a call switches it to communication mode.

In the app's own process the sounds shared a buffer of a few milliseconds
with the busiest moments there are (loading a server, setting up or ending
a call) and came out choppy on Linux Mint. They still play through the app
where the system's player is not available.

The system's player shares the audio graph, though: whatever the app sets
up there reconfigures it for every stream. So the sounds that mark such a
moment wait for it: voice-join plays before the microphone opens, voice-leave
and terminated before the call ends, and share-start only once the share is
set up (codec probe, encoders, a program's sound through venmic and the
virtual microphone). Played as the video was published, it came out choppy
while a game's music was playing; share-stop and share-leave never did.

## In the code

- `client/src/renderer/lib/sounds.svelte.ts`: sounds are kept per server
  (versions are counted per server; the WAV files lie in a folder per server
  under `userData/sounds/`), and the server `Sounds.load` was last called for
  is the one that plays. `Sounds.load` decodes every
  sound once per version (for the system's player in an
  `OfflineAudioContext`, which opens no output device) and opens the running
  context at once, so it is warm by the first sound. A fresh context starts
  its first sound no earlier than `warmUp` (0.4 s): the device it just opened needs a moment until it really plays,
  and the start of the first sound (`server-connected`, at the app's start)
  was lost meanwhile. `padding` (0.1 s before, 0.15 s after) is the silence
  around each WAV for the system's player; the tail covers a player that
  reports the end early. `follow` moves the running context to the chosen
  output, so that device stays awake (#88: a Bluetooth speaker reports ready
  long before it plays). `playToEnd` gives up after 4.5 s (sounds are at
  most 4 s), so a stalled sound holds nothing up.
- `client/src/main/sounds.ts`: `paplay` finds a chosen output by its
  PulseAudio sink description, which is what Chromium shows as a device's
  label; a label it cannot find, and any chosen device on macOS (`afplay`
  plays on the system output only), falls back to the renderer. Event names
  and versions are the only input that reaches the file system.
- `client/src/renderer/lib/voice.svelte.ts`: `join` plays `voice-join` and
  opens the microphone after it; `leave` silences the user at once, plays
  the sound to its end and disconnects after it. While a room is being left
  no `member-leave` or `stream-stop` plays in it, and someone who leaves
  while sharing triggers only `member-leave` (their share ends a moment
  before they go). `share-start` plays from `startScreenShare` once codec
  probe, encoders and a program's sound (venmic) are set up.
- Quitting (desktop): `App.svelte` plays `terminated` before anything in
  `lib/quit.ts` (leaving the call) runs; the main process waits for it at
  most `farewellWaitMs` (6 s, `client/src/main/main.ts`), which covers the
  renderer's 4.5 s and what `lib/quit.ts` does after it. Web and Android
  have no quit of their own: signing out plays `terminated` alone, not
  `voice-leave` as well (`Main.svelte`).
