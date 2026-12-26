import { test } from 'node:test';
import assert from 'node:assert/strict';
import { registerHooks } from 'node:module';
registerHooks({ resolve(specifier, context, next) {
  if (specifier.endsWith('pcm_worklet.ts?worker&url')) return { url: 'data:text/javascript,export default "worklet.js"', shortCircuit: true };
  return next(specifier, context);
} });
const { toggleLive, stopLive, muteLive } = await import('../src/lib/live.ts');
const flush = () => new Promise(resolve => setImmediate(resolve));

function setup(t, grant = {}) {
  t.after(() => stopLive());
  const states = [], retryTimes = [], sockets = [], timers = [], contexts = [];
  const track = { enabled: true, stopped: false, stop() { this.stopped = true; } };
  const mic = { getTracks: () => [track], getAudioTracks: () => [track] };
  function global(name, value) {
    const old = Object.getOwnPropertyDescriptor(globalThis, name);
    Object.defineProperty(globalThis, name, { configurable: true, value });
    t.after(() => { if (old) Object.defineProperty(globalThis, name, old); else delete globalThis[name]; });
  }
  global('isSecureContext', true);
  global('navigator', { mediaDevices: { getUserMedia: async () => mic } });
  global('window', { setTimeout(fn, ms) { const timer = { fn, ms }; timers.push(timer); return timer; }, clearTimeout(timer) { if (timer) timer.cleared = true; } });
  global('AudioContext', class {
    constructor() { contexts.push(this); this.audioWorklet = { addModule: async () => {} }; }
    resume() { return Promise.resolve(); }
    close() { this.closed = true; return Promise.resolve(); }
    createMediaStreamSource() { return { connect() {} }; }
  });
  const port = {};
  global('AudioWorkletNode', class { port = port; });
  global('WebSocket', class {
    static OPEN = 1;
    readyState = 1;
    constructor() { sockets.push(this); }
    send() {}
    close() { this.closed = true; }
  });
  let signal;
  let uploadOK = true;
  const uploads = [];
  global('fetch', async (url, options) => {
    if (url === '/ui/api/live-transcript') { uploads.push({ options, body: JSON.parse(options.body) }); return { ok: uploadOK }; }
    signal = options.signal;
    return { ok: true, json: async () => ({ session_id: 7, token: 'test', model: 'test', system_instruction: '', expires_at: new Date(Date.now() + 900000).toISOString(), ...grant }) };
  });
  const finished = [];
  const ui = { status: key => states.push(key), retryAfter: at => retryTimes.push(at), running() {}, expires() {}, transcript() {}, finished: (id, turns) => finished.push({ id, turns }) };
  return { port, failUploads() { uploadOK = false; }, ui, finished, states, retryTimes, sockets, timers, track, mic, contexts, uploads, signal: () => signal };
}

test('Live mute disables microphone tracks; stopping aborts and closes all resources', async t => {
  const f = setup(t);
  toggleLive(f.ui, 'ja-JP');
  await flush();
  f.sockets[0].onmessage({ data: JSON.stringify({ setupComplete: {} }) });
  await flush();
  assert.equal(f.states.at(-1), 'msgListening');
  muteLive(true);
  assert.equal(f.track.enabled, false);
  muteLive(false);
  assert.equal(f.track.enabled, true);
  stopLive();
  assert.equal(f.signal().aborted, true);
  assert.equal(f.track.stopped, true);
  assert.ok(f.contexts.every(c => c.closed));
  assert.equal(f.sockets[0].closed, true);
  assert.ok(f.timers.every(timer => timer.cleared));
});

test('cancelling during microphone permission stops a late stream without issuing a token', async t => {
  const f = setup(t);
  let grantMic, requests = 0;
  navigator.mediaDevices.getUserMedia = () => new Promise(resolve => { grantMic = resolve; });
  globalThis.fetch = async () => { requests++; };
  toggleLive(f.ui, 'ja-JP');
  stopLive();
  grantMic(f.mic);
  await flush();
  assert.equal(requests, 0);
  assert.equal(f.track.stopped, true);
  assert.equal(f.states.at(-1), 'msgEnded');
});

test('connection timeout and malformed socket data close the microphone', async t => {
  const f = setup(t);
  toggleLive(f.ui, 'ja-JP');
  await flush();
  f.timers.find(timer => timer.ms === 60000).fn();
  assert.equal(f.states.at(-1), 'msgTimeout');
  assert.equal(f.track.stopped, true);
  toggleLive(f.ui, 'ja-JP');
  await flush();
  f.sockets.at(-1).onmessage({ data: '{broken' });
  await flush();
  assert.equal(f.states.at(-1), 'msgError');
});

test('unsupported browsers show guidance before requesting microphone access', t => {
  const f = setup(t);
  Object.defineProperty(globalThis, 'isSecureContext', { configurable: true, value: false });
  toggleLive(f.ui, 'ja-JP');
  assert.deepEqual(f.states, ['msgUnsupported']);
  assert.equal(f.contexts.length, 0);
});

test('a rate-limited session reports the retry deadline and closes the microphone', async t => {
  const f = setup(t);
  const now = Date.now();
  t.mock.method(Date, 'now', () => now);
  globalThis.fetch = async () => new Response(null, { status: 429, headers: { 'Retry-After': '120' } });
  toggleLive(f.ui, 'ja-JP');
  await flush();
  assert.deepEqual(f.retryTimes, [now + 120_000]);
  assert.equal(f.states.at(-1), 'msgLimited');
  assert.equal(f.track.stopped, true);
  assert.equal(f.sockets.length, 0);
});

test('a retry without a usable delay still reports the rate limit', async t => {
  const f = setup(t);
  for (const header of [null, 'invalid', '0', '-1']) {
    const headers = header === null ? {} : { 'Retry-After': header };
    globalThis.fetch = async () => new Response(null, { status: 429, headers });
    toggleLive(f.ui, 'ja-JP');
    await flush();
    assert.equal(f.states.at(-1), 'msgLimited');
  }
  assert.deepEqual(f.retryTimes, []);
});

test('a rate limit received after cancelling cannot change the retry deadline', async t => {
  const f = setup(t);
  let respond;
  globalThis.fetch = () => new Promise(resolve => { respond = resolve; });
  toggleLive(f.ui, 'ja-JP');
  await flush();
  stopLive();
  respond(new Response(null, { status: 429, headers: { 'Retry-After': '120' } }));
  await flush();
  assert.deepEqual(f.retryTimes, []);
  assert.equal(f.states.at(-1), 'msgEnded');
});

test('the transcript is uploaded after each model turn and again when the session stops', async t => {
  const f = setup(t);
  toggleLive(f.ui, 'ja-JP');
  await flush();
  const send = serverContent => f.sockets[0].onmessage({ data: JSON.stringify({ serverContent }) });
  f.sockets[0].onmessage({ data: JSON.stringify({ setupComplete: {} }) });
  await flush();
  send({ outputTranscription: { text: '「食べる」を' } });
  send({ outputTranscription: { text: '日本語で？' } });
  send({ turnComplete: true });
  await flush();
  assert.equal(f.uploads.length, 1);
  assert.deepEqual(f.uploads[0].body, { session_id: 7, turns: [{ role: 'model', text: '「食べる」を日本語で？' }] });
  assert.equal(f.uploads[0].options.keepalive, true);

  send({ inputTranscription: { text: 'たべる' } });
  await flush();
  assert.equal(f.uploads.length, 1);
  stopLive();
  await flush();
  assert.equal(f.uploads.length, 2);
  assert.deepEqual(f.uploads[1].body.turns.map(turn => turn.role), ['model', 'user']);

  stopLive();
  assert.equal(f.uploads.length, 2);
});

test('a session without spoken turns uploads nothing', async t => {
  const f = setup(t);
  toggleLive(f.ui, 'ja-JP');
  await flush();
  stopLive();
  assert.equal(f.uploads.length, 0);
});

async function talk(f, turns) {
  toggleLive(f.ui, 'ja-JP');
  await flush();
  f.sockets[0].onmessage({ data: JSON.stringify({ setupComplete: {} }) });
  await flush();
  for (const [role, text] of turns) {
    const key = role === 'user' ? 'inputTranscription' : 'outputTranscription';
    f.sockets[0].onmessage({ data: JSON.stringify({ serverContent: { [key]: { text }, turnComplete: true } }) });
    await flush();
  }
  stopLive();
  stopLive();
}

test('a finished conversation with a learner answer is offered for review once', async t => {
  const f = setup(t, { review: true });
  await talk(f, [['model', '「水」は？'], ['user', 'みず']]);
  assert.deepEqual(f.finished, [{ id: 7, turns: [{ role: 'model', text: '「水」は？' }, { role: 'user', text: 'みず' }] }]);
});

test('no review is offered when the server cannot grade or the learner never spoke', async t => {
  const off = setup(t);
  await talk(off, [['model', '「水」は？'], ['user', 'みず']]);
  assert.deepEqual(off.finished, []);

  const silent = setup(t, { review: true });
  await talk(silent, [['model', '「水」は？']]);
  assert.deepEqual(silent.finished, []);
});

test('stopping retries a turn rejected by the server', async t => {
  const f = setup(t);
  f.failUploads();
  await talk(f, [['user', 'こんにちは']]);
  assert.equal(f.uploads.length, 2);
  assert.deepEqual(f.uploads[1].body, f.uploads[0].body);
});

test('large transcripts use regular uploads based on UTF-8 size', async t => {
  const f = setup(t);
  await talk(f, [['user', 'あ'.repeat(22000)]]);
  assert.equal(f.uploads[0].options.keepalive, false);
});

test('mic frames resume after the socket backlog drains', async t => {
  const f = setup(t);
  toggleLive(f.ui, 'ja-JP');
  await flush();
  const ws = f.sockets[0];
  ws.onmessage({ data: JSON.stringify({ setupComplete: {} }) });
  await flush();
  let sent = 0;
  ws.send = () => sent++;
  ws.bufferedAmount = 64 * 1024;
  f.port.onmessage({ data: new ArrayBuffer(3200) });
  assert.equal(sent, 0);
  ws.bufferedAmount = 0;
  f.port.onmessage({ data: new ArrayBuffer(3200) });
  assert.equal(sent, 1);
});
