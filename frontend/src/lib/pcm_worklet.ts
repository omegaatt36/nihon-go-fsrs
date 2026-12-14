// Mic capture for the Gemini Live voice chat. It runs inside the
// AudioWorkletGlobalScope, whose globals are not in the DOM lib, so the two it
// uses are declared here. live.ts loads the compiled file via addModule and
// creates the context at 16 kHz, which is the rate the Live API takes.
export {};

declare class AudioWorkletProcessor {
  readonly port: MessagePort;
}
declare function registerProcessor(name: string, processor: new () => AudioWorkletProcessor): void;

// 100 ms of 16 kHz audio per message keeps latency low without flooding the socket.
const CHUNK_SAMPLES = 1600;

class PcmCapture extends AudioWorkletProcessor {
  private chunk = new Int16Array(CHUNK_SAMPLES);
  private filled = 0;

  process(inputs: Float32Array[][]): boolean {
    const mono = inputs[0]?.[0];
    if (!mono) return true;
    for (const sample of mono) {
      const clamped = Math.max(-1, Math.min(1, sample));
      this.chunk[this.filled++] = clamped < 0 ? clamped * 0x8000 : clamped * 0x7fff;
      if (this.filled === CHUNK_SAMPLES) {
        const out = this.chunk.slice();
        this.port.postMessage(out.buffer, [out.buffer]);
        this.filled = 0;
      }
    }
    return true;
  }
}

registerProcessor("pcm-capture", PcmCapture);
