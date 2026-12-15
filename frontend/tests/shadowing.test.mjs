import test from 'node:test';
import assert from 'node:assert/strict';
import { Take } from '../src/lib/shadowing.ts';

function microphone(t) {
  const stop = t.mock.fn();
  const stream = { getTracks: () => [{ stop }] };
  const getUserMedia = t.mock.fn(async () => stream);
  Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: { getUserMedia } });
  t.after(() => { delete navigator.mediaDevices; delete globalThis.MediaRecorder; });
  return { stop, getUserMedia };
}

test('changing sentence while permission is pending releases the late stream', async t => {
  const { stop } = microphone(t);
  const take = new Take();
  const started = take.start(assert.fail, assert.fail);
  take.dispose();
  await started;
  assert.equal(stop.mock.callCount(), 1);
});

test('recording stops the mic and returns the original media format', async t => {
  const { stop } = microphone(t);
  globalThis.MediaRecorder = class {
    start() { this.state = 'recording'; }
    stop() {
      this.state = 'inactive';
      this.ondataavailable({ data: new Blob(['voice'], { type: 'audio/mp4' }) });
      this.onstop();
    }
  };
  const take = new Take();
  let audio;
  await take.start(blob => { audio = blob; }, assert.fail);
  take.stop();
  take.dispose();
  assert.equal(stop.mock.callCount(), 1);
  assert.equal(audio.type, 'audio/mp4');
  assert.equal(await audio.text(), 'voice');
});

test('unsupported recording format releases the microphone', async t => {
  const { stop } = microphone(t);
  globalThis.MediaRecorder = class { constructor() { throw new Error('unsupported'); } };
  const failed = t.mock.fn();
  await new Take().start(assert.fail, failed);
  assert.equal(failed.mock.callCount(), 1);
  assert.equal(stop.mock.callCount(), 1);
});
