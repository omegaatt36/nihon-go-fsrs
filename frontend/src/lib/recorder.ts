import workletURL from './pcm_worklet.ts?worker&url';
import { SPEAK_MAX_SECONDS, SPEAK_RATE, encodeWav, trimChunks } from './wav';

/** Whether this browser can record for pronunciation scoring. */
export function canRecord(): boolean {
  return globalThis.isSecureContext && !!navigator.mediaDevices?.getUserMedia && typeof AudioContext !== 'undefined' && typeof AudioWorkletNode !== 'undefined';
}

/**
 * Records one take from the microphone as 16 kHz mono WAV. It stops by itself
 * after the longest take the server accepts; `stop` ends it sooner.
 */
export class Recorder {
  private context: AudioContext | null = null;
  private mic: MediaStream | null = null;
  private chunks: Int16Array[] = [];
  private timer = 0;
  private done: ((wav: Uint8Array | null) => void) | null = null;
  readonly result: Promise<Uint8Array | null>;

  constructor() {
    this.result = new Promise((resolve) => { this.done = resolve; });
  }

  async start(): Promise<void> {
    this.context = new AudioContext({ sampleRate: SPEAK_RATE });
    try {
      this.mic = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } });
      if (!this.done) { this.release(); return; }
      await this.context.audioWorklet.addModule(workletURL);
      if (!this.done) return;
      const node = new AudioWorkletNode(this.context, 'pcm-capture');
      node.port.onmessage = (e: MessageEvent<ArrayBuffer>) => { this.chunks.push(new Int16Array(e.data)); };
      this.context.createMediaStreamSource(this.mic).connect(node);
      await this.context.resume();
      if (!this.done) return;
      this.timer = window.setTimeout(() => this.stop(), SPEAK_MAX_SECONDS * 1000);
    } catch (err) {
      this.release();
      throw err;
    }
  }

  /** Ends the take and resolves `result` with the WAV bytes. */
  stop(): void {
    if (!this.done) return;
    const done = this.done;
    this.done = null;
    this.release();
    done(encodeWav(trimChunks(this.chunks)));
  }

  /** Releases the microphone without producing a take. */
  cancel(): void {
    this.done?.(null);
    this.done = null;
    this.release();
  }

  private release(): void {
    window.clearTimeout(this.timer);
    this.mic?.getTracks().forEach((track) => track.stop());
    this.mic = null;
    void this.context?.close();
    this.context = null;
  }
}
