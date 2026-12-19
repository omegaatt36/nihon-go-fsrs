import { test } from 'node:test';
import assert from 'node:assert/strict';
import { Player, SLOW_RATE, kanaSpeech } from '../src/lib/audio.ts';

function audio() {
  return { src: '', preload: '', pause() {}, play: async () => {} };
}

test('stored audio reports loading, playing, and completion', () => {
  const el = audio();
  const states = [];
  const player = new Player((state) => states.push(state), el);
  player.play('a.mp3', 'あ');
  assert.equal(states.at(-1).status, 'loading');
  el.onplaying();
  assert.equal(states.at(-1).status, 'playing');
  el.onended();
  assert.equal(states.at(-1).status, 'ended');
});

test('a blocked play reports an error and retry can succeed', async () => {
  const el = audio();
  const states = [];
  el.play = async () => { throw new Error('NotAllowedError'); };
  const player = new Player((state) => states.push(state), el);
  player.play('a.mp3', 'あ');
  await Promise.resolve();
  assert.equal(states.at(-1).status, 'error');
  el.play = async () => {};
  player.play('a.mp3', 'あ');
  el.onplaying();
  assert.equal(states.at(-1).status, 'playing');
});

test('missing and undecodable audio stays visibly failed without silently substituting speech', () => {
  const el = audio();
  const states = [];
  const player = new Player((state) => states.push(state), el);
  player.play('missing.mp3', 'あ');
  el.onerror();
  assert.equal(states.at(-1).status, 'error');
  assert.equal(states.at(-1).audio, 'missing.mp3');
});

test('stopping prevents a delayed rejection from changing the next screen', async () => {
  const el = audio();
  const states = [];
  let reject;
  el.play = () => new Promise((_, no) => { reject = no; });
  const player = new Player((state) => states.push(state), el);
  player.play('a.mp3');
  player.stop();
  reject(new Error('aborted'));
  await Promise.resolve();
  assert.equal(states.at(-1).status, 'idle');
});

test('unlocking on the first gesture never replaces a listening clip with silence', () => {
  const el = audio();
  const player = new Player(() => {}, el);
  player.play('a.mp3');
  player.unlock();
  assert.equal(el.src, '/ui/static/audio/a.mp3');
});

test('speech fallback reports completion and failure instead of leaving listening locked silently', t => {
  const originalSpeech = Object.getOwnPropertyDescriptor(globalThis, 'speechSynthesis');
  const originalUtterance = Object.getOwnPropertyDescriptor(globalThis, 'SpeechSynthesisUtterance');
  let utterance;
  Object.defineProperty(globalThis, 'speechSynthesis', { configurable: true, value: { cancel() {}, speak(value) { utterance = value; } } });
  Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', { configurable: true, value: class { constructor(text) { this.text = text; } } });
  t.after(() => {
    if (originalSpeech) Object.defineProperty(globalThis, 'speechSynthesis', originalSpeech);
    else delete globalThis.speechSynthesis;
    if (originalUtterance) Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', originalUtterance);
    else delete globalThis.SpeechSynthesisUtterance;
  });
  const states = [];
  const player = new Player((state) => states.push(state), audio());
  player.play('', 'あ');
  utterance.onstart();
  assert.equal(states.at(-1).status, 'playing');
  utterance.onend();
  assert.equal(states.at(-1).status, 'ended');
  player.play('', 'あ');
  utterance.onerror();
  assert.equal(states.at(-1).status, 'error');
});

test('slow playback sets the rate on stored audio and reports it', () => {
  const el = audio();
  const states = [];
  const player = new Player((state) => states.push(state), el);
  player.play('a.mp3', 'あ', SLOW_RATE);
  assert.equal(el.playbackRate, SLOW_RATE);
  assert.equal(el.defaultPlaybackRate, SLOW_RATE);
  assert.equal(el.preservesPitch, true);
  el.onplaying();
  assert.deepEqual(states.at(-1), { status: 'playing', audio: 'a.mp3', text: 'あ', rate: SLOW_RATE });
  player.play('a.mp3', 'あ');
  assert.equal(el.playbackRate, 1);
  assert.equal(states.at(-1).rate, 1);
});

test('slow playback slows the speech fallback too', t => {
  const originalSpeech = Object.getOwnPropertyDescriptor(globalThis, 'speechSynthesis');
  const originalUtterance = Object.getOwnPropertyDescriptor(globalThis, 'SpeechSynthesisUtterance');
  let utterance;
  Object.defineProperty(globalThis, 'speechSynthesis', { configurable: true, value: { cancel() {}, speak(value) { utterance = value; } } });
  Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', { configurable: true, value: class { constructor(text) { this.text = text; } } });
  t.after(() => {
    if (originalSpeech) Object.defineProperty(globalThis, 'speechSynthesis', originalSpeech);
    else delete globalThis.speechSynthesis;
    if (originalUtterance) Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', originalUtterance);
    else delete globalThis.SpeechSynthesisUtterance;
  });
  const player = new Player(() => {}, audio());
  player.play('', 'あ', SLOW_RATE);
  assert.equal(utterance.rate, SLOW_RATE);
  player.play('', 'あ');
  assert.equal(utterance.rate, 1);
});

test('the speech fallback speaks in the deployment voice', t => {
  const originalSpeech = Object.getOwnPropertyDescriptor(globalThis, 'speechSynthesis');
  const originalUtterance = Object.getOwnPropertyDescriptor(globalThis, 'SpeechSynthesisUtterance');
  let utterance;
  Object.defineProperty(globalThis, 'speechSynthesis', { configurable: true, value: { cancel() {}, speak(value) { utterance = value; } } });
  Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', { configurable: true, value: class { constructor(text) { this.text = text; } } });
  t.after(() => {
    if (originalSpeech) Object.defineProperty(globalThis, 'speechSynthesis', originalSpeech);
    else delete globalThis.speechSynthesis;
    if (originalUtterance) Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', originalUtterance);
    else delete globalThis.SpeechSynthesisUtterance;
  });
  const player = new Player(() => {}, audio());
  player.play('', 'あ');
  assert.equal(utterance.lang, 'ja-JP');
  player.voice = 'en-US';
  player.play('', 'apple');
  assert.equal(utterance.lang, 'en-US');
});

test('kanaSpeech maps particle homographs to katakana and preserves other kana', () => {
  assert.equal(kanaSpeech('は'), 'ハ');
  assert.equal(kanaSpeech('へ'), 'ヘ');
  assert.equal(kanaSpeech('あ'), 'あ');
  assert.equal(kanaSpeech('ハ'), 'ハ');
  assert.equal(kanaSpeech(''), '');
});

test('versioned manifest refs keep cache-busting query params when setting Audio src', () => {
  const el = audio();
  const player = new Player(() => {}, el);
  player.play('words/hana.mp3?v=bbbb2222', 'はな');
  assert.equal(el.src, '/ui/static/audio/words/hana.mp3?v=bbbb2222');
});
