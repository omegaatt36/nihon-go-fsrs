/** Sample rate the pronunciation recorder captures at and the server accepts. */
export const SPEAK_RATE = 16000;
/** Longest recording the server accepts, in seconds. */
export const SPEAK_MAX_SECONDS = 10;

/** Wraps 16-bit mono PCM chunks in a canonical 44-byte WAV header. */
export function encodeWav(chunks: Int16Array[], rate = SPEAK_RATE): Uint8Array {
  const samples = chunks.reduce((sum, chunk) => sum + chunk.length, 0);
  const out = new Uint8Array(44 + samples * 2);
  const view = new DataView(out.buffer);
  const text = (offset: number, value: string) => { for (let i = 0; i < value.length; i++) out[offset + i] = value.charCodeAt(i); };
  text(0, 'RIFF');
  view.setUint32(4, 36 + samples * 2, true);
  text(8, 'WAVEfmt ');
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, rate, true);
  view.setUint32(28, rate * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  text(36, 'data');
  view.setUint32(40, samples * 2, true);
  let offset = 44;
  for (const chunk of chunks) {
    for (const sample of chunk) { view.setInt16(offset, sample, true); offset += 2; }
  }
  return out;
}

/** Keeps at most `max` samples, dropping whatever arrives after the limit. */
export function trimChunks(chunks: Int16Array[], max = SPEAK_RATE * SPEAK_MAX_SECONDS): Int16Array[] {
  const out: Int16Array[] = [];
  let left = max;
  for (const chunk of chunks) {
    if (left <= 0) break;
    out.push(chunk.length > left ? chunk.subarray(0, left) : chunk);
    left -= Math.min(chunk.length, left);
  }
  return out;
}
