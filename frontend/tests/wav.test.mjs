import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SPEAK_RATE, encodeWav, trimChunks } from '../src/lib/wav.ts';

test('a take is wrapped in the 16 kHz mono PCM header the server checks', () => {
  const wav = encodeWav([new Int16Array([1, -1]), new Int16Array([256])], SPEAK_RATE);
  const view = new DataView(wav.buffer, wav.byteOffset, wav.byteLength);
  const text = (at) => String.fromCharCode(...wav.subarray(at, at + 4));
  assert.equal(wav.length, 44 + 6);
  assert.equal(text(0), 'RIFF');
  assert.equal(view.getUint32(4, true), 36 + 6);
  assert.equal(text(8), 'WAVE');
  assert.equal(text(12), 'fmt ');
  assert.equal(view.getUint16(20, true), 1);
  assert.equal(view.getUint16(22, true), 1);
  assert.equal(view.getUint32(24, true), 16000);
  assert.equal(view.getUint32(28, true), 32000);
  assert.equal(view.getUint16(34, true), 16);
  assert.equal(text(36), 'data');
  assert.equal(view.getUint32(40, true), 6);
  assert.deepEqual([view.getInt16(44, true), view.getInt16(46, true), view.getInt16(48, true)], [1, -1, 256]);
});

test('a take is cut to the longest the server accepts', () => {
  const kept = trimChunks([new Int16Array(3), new Int16Array(3), new Int16Array(3)], 5);
  assert.deepEqual(kept.map((chunk) => chunk.length), [3, 2]);
  assert.equal(trimChunks([new Int16Array(2)], 5)[0].length, 2);
});
