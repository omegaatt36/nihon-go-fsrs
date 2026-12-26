// Gemini Live voice chat. The page asks the server for a single-use token
// (POST /ui/api/live-token, which also carries today's study digest as the
// system instruction), then talks to the Live API over a WebSocket directly:
// 16 kHz PCM from the mic goes up, 24 kHz PCM comes back and is played
// gaplessly. The API key never reaches the browser.
//
// This file owns the audio pipeline only. What the user sees is reported
// through LiveUI, so the component decides how to show it.

import { getAPILocale } from "./api.ts";
import workletURL from "./pcm_worklet.ts?worker&url";

const LIVE_WS_URL =
  "wss://generativelanguage.googleapis.com/ws/google.ai.generativelanguage.v1beta.GenerativeService.BidiGenerateContentConstrained";
const CAPTURE_RATE = 16000;
const PLAYBACK_RATE = 24000;
// The token's own expiry cuts the conversation off; stop a little earlier so the user sees why.
const EXPIRY_MARGIN_MS = 5000;

interface LiveGrant {
  session_id: number;
  token: string;
  model: string;
  system_instruction: string;
  expires_at: string;
  /** The server can grade the learner's answers once the conversation ends. */
  review?: boolean;
}

interface LiveServerMessage {
  setupComplete?: object;
  goAway?: object;
  serverContent?: {
    interrupted?: boolean;
    turnComplete?: boolean;
    modelTurn?: { parts?: Array<{ inlineData?: { data: string } }> };
    inputTranscription?: { text?: string };
    outputTranscription?: { text?: string };
  };
}

export type Role = "user" | "model";

export type StatusKey =
  | "msgUnsupported"
  | "msgTimeout"
  | "msgConnecting"
  | "msgListening"
  | "msgEnded"
  | "msgExpired"
  | "msgMicDenied"
  | "msgForbidden"
  | "msgLimited"
  | "msgTokenFailed"
  | "msgError";

export interface LiveUI {
  readonly mission?: string;
  status(key: StatusKey): void;
  running(on: boolean): void;
  expires(at: number): void;
  retryAfter(at: number): void;
  /** `fresh` starts a new transcript line; otherwise `text` extends the last one. */
  transcript(role: Role, text: string, fresh: boolean): void;
  /** The conversation ended and its answers can be reviewed against the schedule. */
  finished(sessionId: number, turns: LiveTurn[]): void;
}

export interface LiveTurn {
  role: Role;
  text: string;
}

function bytesToBase64(bytes: Uint8Array): string {
  return btoa(String.fromCharCode(...bytes));
}

function base64ToBytes(b64: string): Uint8Array {
  return Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
}

class LiveSession {
  private ws: WebSocket | null = null;
  private mic: MediaStream | null = null;
  private capture: AudioContext;
  private playback: AudioContext;
  private playhead = 0;
  private playing = new Set<AudioBufferSourceNode>();
  private ready = false;
  private stopped = false;
  private readonly request = new AbortController();
  private connectTimer: number | undefined;
  private expiryTimer: number | undefined;
  private lineRole: Role | null = null;
  private sessionId = 0;
  private turns: LiveTurn[] = [];
  private reviewable = false;
  private unsent = false;

  private ui: LiveUI;
  private voice: string;

  constructor(ui: LiveUI, voice: string) {
    this.ui = ui;
    this.voice = voice;
    // Created inside the click handler's synchronous part, before any await,
    // so iOS still counts them as started by a user gesture.
    this.capture = new AudioContext({ sampleRate: CAPTURE_RATE });
    this.playback = new AudioContext({ sampleRate: PLAYBACK_RATE });
    void this.capture.resume();
    void this.playback.resume();
  }

  async start(): Promise<void> {
    this.ui.status("msgConnecting");
    this.ui.running(true);
    this.connectTimer = window.setTimeout(() => this.stop("msgTimeout"), 60000);

    // Mic first: the token's start window is short, and a permission prompt can outlast it.
    this.mic = await navigator.mediaDevices.getUserMedia({
      audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true },
    });
    if (this.stopped) { this.mic.getTracks().forEach((track) => track.stop()); return; }
    await this.capture.audioWorklet.addModule(workletURL);
    if (this.stopped) return;
    const node = new AudioWorkletNode(this.capture, "pcm-capture");
    node.port.onmessage = (e: MessageEvent<ArrayBuffer>) => this.sendAudio(e.data);
    this.capture.createMediaStreamSource(this.mic).connect(node);

    const grant = await this.fetchGrant();
    if (this.stopped) return;
    this.sessionId = grant.session_id;
    this.reviewable = grant.review === true;
    const expires = Date.parse(grant.expires_at) - EXPIRY_MARGIN_MS;
    if (!Number.isFinite(expires) || expires <= Date.now()) throw new Error("msgTokenFailed");
    this.ui.expires(expires);
    this.expiryTimer = window.setTimeout(
      () => this.stop("msgExpired"),
      Math.max(0, expires - Date.now()),
    );
    this.connect(grant);
  }

  private async fetchGrant(): Promise<LiveGrant> {
    const loc = getAPILocale();
    const init: RequestInit = { method: "POST", signal: this.request.signal };
    if (loc) init.headers = { "X-Nihongo-Locale": loc };
    const query = this.ui.mission ? '?' + new URLSearchParams({ mission: this.ui.mission }) : '';
    const res = await fetch("/ui/api/live-token" + query, init);
    if (res.status === 403) throw new Error("msgForbidden");
    if (res.status === 429) {
      const delay = res.headers.get("Retry-After") ?? "";
      if (!this.stopped && /^\d+$/.test(delay)) {
        const now = Date.now();
        const retryAt = now + Number(delay) * 1000;
        if (Number.isSafeInteger(retryAt) && retryAt > now) this.ui.retryAfter(retryAt);
      }
      throw new Error("msgLimited");
    }
    if (!res.ok) throw new Error("msgTokenFailed");
    return (await res.json()) as LiveGrant;
  }

  private connect(grant: LiveGrant): void {
    const ws = new WebSocket(`${LIVE_WS_URL}?access_token=${encodeURIComponent(grant.token)}`);
    this.ws = ws;
    ws.onopen = () => {
      ws.send(
        JSON.stringify({
          setup: {
            model: grant.model,
            generationConfig: { responseModalities: ["AUDIO"] },
            systemInstruction: { parts: [{ text: grant.system_instruction }] },
            inputAudioTranscription: { languageCodes: [getAPILocale() === "en" ? "en-US" : "zh-TW", this.voice] },
            outputAudioTranscription: {},
          },
        }),
      );
    };
    ws.onmessage = (e: MessageEvent<string | Blob>) => {
      // The API sends JSON in binary frames, so a Blob is the normal case.
      const text = typeof e.data === "string" ? Promise.resolve(e.data) : e.data.text();
      void text.then((raw) => {
        if (!this.stopped) this.handle(JSON.parse(raw) as LiveServerMessage);
      }).catch(() => this.stop("msgError"));
    };
    ws.onerror = () => this.stop("msgError");
    ws.onclose = () => this.stop(this.ready ? "msgEnded" : "msgError");
  }

  private handle(msg: LiveServerMessage): void {
    if (msg.setupComplete) {
      window.clearTimeout(this.connectTimer);
      this.ready = true;
      this.ui.status("msgListening");
      return;
    }
    if (msg.goAway) {
      this.stop("msgExpired");
      return;
    }
    const content = msg.serverContent;
    if (!content) return;
    if (content.interrupted) this.clearPlayback();
    for (const part of content.modelTurn?.parts ?? []) {
      if (part.inlineData) this.play(base64ToBytes(part.inlineData.data));
    }
    if (content.inputTranscription?.text) this.appendTranscript("user", content.inputTranscription.text);
    if (content.outputTranscription?.text) this.appendTranscript("model", content.outputTranscription.text);
    if (content.turnComplete) {
      this.lineRole = null;
      this.flushTranscript();
    }
  }

  private sendAudio(pcm: ArrayBuffer): void {
    if (!this.ready || this.ws?.readyState !== WebSocket.OPEN) return;
    // Drop stale microphone frames once roughly a second of encoded audio is queued.
    if (this.ws.bufferedAmount >= 44 * 1024) return;
    this.ws.send(
      JSON.stringify({
        realtimeInput: { audio: { data: bytesToBase64(new Uint8Array(pcm)), mimeType: `audio/pcm;rate=${CAPTURE_RATE}` } },
      }),
    );
  }

  // play queues one PCM16 chunk right after the previous one, so chunk
  // boundaries never gap or overlap.
  private play(bytes: Uint8Array): void {
    const pcm = new Int16Array(bytes.buffer, bytes.byteOffset, bytes.byteLength >> 1);
    const buffer = this.playback.createBuffer(1, pcm.length, PLAYBACK_RATE);
    const samples = buffer.getChannelData(0);
    for (let i = 0; i < pcm.length; i++) samples[i] = pcm[i] / 0x8000;

    const source = this.playback.createBufferSource();
    source.buffer = buffer;
    source.connect(this.playback.destination);
    const startAt = Math.max(this.playhead, this.playback.currentTime);
    source.start(startAt);
    this.playhead = startAt + buffer.duration;
    this.playing.add(source);
    source.onended = () => this.playing.delete(source);
  }

  // The user talked over the model: drop whatever is still queued.
  private clearPlayback(): void {
    for (const source of this.playing) source.stop();
    this.playing.clear();
    this.playhead = 0;
  }

  private appendTranscript(role: Role, text: string): void {
    const fresh = this.lineRole !== role;
    this.ui.transcript(role, text, fresh);
    if (fresh || !this.turns.length) this.turns.push({ role, text });
    else this.turns[this.turns.length - 1].text += text;
    this.lineRole = role;
    this.unsent = true;
  }

  // The server keeps the transcript for prompt tuning. The whole transcript is
  // sent each time, so a lost request is repaired by the next one; keepalive
  // lets the final upload outlive a closing page.
  private flushTranscript(): void {
    if (!this.sessionId || !this.unsent) return;
    this.unsent = false;
    const body = JSON.stringify({ session_id: this.sessionId, turns: this.turns });
    fetch("/ui/api/live-transcript", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body,
      // The browser limits in-flight keepalive bodies to 64 KiB.
      keepalive: new TextEncoder().encode(body).byteLength <= 64 * 1024,
    }).then((response) => {
      if (!response.ok) this.unsent = true;
    }).catch(() => { this.unsent = true; });
  }

  mute(muted: boolean): void {
    this.mic?.getAudioTracks().forEach((track) => { track.enabled = !muted; });
  }

  // stop is idempotent: socket close, timer expiry and the user's tap can all race into it.
  stop(statusKey: StatusKey): void {
    if (this.stopped) return;
    this.stopped = true;
    this.flushTranscript();
    window.clearTimeout(this.expiryTimer);
    window.clearTimeout(this.connectTimer);
    this.request.abort();
    this.clearPlayback();
    this.ws?.close();
    this.mic?.getTracks().forEach((t) => t.stop());
    void this.capture.close();
    void this.playback.close();
    if (session === this) session = null;
    this.ui.status(statusKey);
    this.ui.running(false);
    if (this.reviewable && this.sessionId && this.turns.some((turn) => turn.role === "user")) {
      this.ui.finished(this.sessionId, this.turns.map((turn) => ({ ...turn })));
    }
  }
}

let session: LiveSession | null = null;

async function startSession(ui: LiveUI, voice: string): Promise<void> {
  if (!globalThis.isSecureContext || !navigator.mediaDevices?.getUserMedia ||
      typeof AudioContext === "undefined" || typeof AudioWorkletNode === "undefined") {
    ui.status("msgUnsupported");
    return;
  }
  let next: LiveSession | null = null;
  try {
    next = new LiveSession(ui, voice);
    session = next;
    await next.start();
  } catch (err) {
    if (!next) { ui.status("msgError"); ui.running(false); return; }
    const name = err instanceof DOMException ? err.name : "";
    if (name === "NotAllowedError" || name === "NotFoundError") next.stop("msgMicDenied");
    else next.stop(err instanceof Error && err.message.startsWith("msg") ? (err.message as StatusKey) : "msgError");
  }
}

/** voice is the BCP 47 tag the learner's target-language speech is transcribed in. */
export function toggleLive(ui: LiveUI, voice: string): void {
  if (session) session.stop("msgEnded");
  else void startSession(ui, voice);
}
export function stopLive(): void { session?.stop("msgEnded"); }

export function muteLive(muted: boolean): void { session?.mute(muted); }
