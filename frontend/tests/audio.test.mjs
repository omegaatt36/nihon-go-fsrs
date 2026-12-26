import { test } from 'node:test';
import assert from 'node:assert/strict';
import { Player, SLOW_RATE, SPEECH_START_TIMEOUT, kanaSpeech, matchVoice, wordSpeech } from '../src/lib/audio.ts';

function audio() {
  return { src: '', preload: '', pause() {}, play: async () => {} };
}

// Installs a browser speech engine with the given voices and records what it is asked to say.
function fakeSpeech(t, voices = []) {
  const originalSpeech = Object.getOwnPropertyDescriptor(globalThis, 'speechSynthesis');
  const originalUtterance = Object.getOwnPropertyDescriptor(globalThis, 'SpeechSynthesisUtterance');
  const engine = { spoken: [], cancelled: 0 };
  Object.defineProperty(globalThis, 'speechSynthesis', {
    configurable: true,
    value: { cancel() { engine.cancelled++; }, speak(value) { engine.spoken.push(value); }, getVoices: () => voices },
  });
  Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', { configurable: true, value: class { constructor(text) { this.text = text; } } });
  t.after(() => {
    if (originalSpeech) Object.defineProperty(globalThis, 'speechSynthesis', originalSpeech);
    else delete globalThis.speechSynthesis;
    if (originalUtterance) Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', originalUtterance);
    else delete globalThis.SpeechSynthesisUtterance;
  });
  return engine;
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

test('speech fallback reports completion, and a failed engine leaves the line without audio', t => {
  const engine = fakeSpeech(t);
  const states = [];
  const player = new Player((state) => states.push(state), audio());
  player.play('', 'あ');
  engine.spoken.at(-1).onstart();
  assert.equal(states.at(-1).status, 'playing');
  engine.spoken.at(-1).onend();
  assert.equal(states.at(-1).status, 'ended');
  player.play('', 'あ');
  engine.spoken.at(-1).onerror({ error: 'synthesis-failed' });
  assert.equal(states.at(-1).status, 'unavailable');
});

test('speech cut off by other audio can be retried', t => {
  const engine = fakeSpeech(t);
  const states = [];
  const player = new Player((state) => states.push(state), audio());
  player.play('', 'あ');
  engine.spoken.at(-1).onerror({ error: 'interrupted' });
  assert.equal(states.at(-1).status, 'error');
});

test('a line without a clip is unavailable when the browser has no speech', () => {
  const states = [];
  const player = new Player((state) => states.push(state), audio());
  player.play('', 'あ');
  assert.equal(states.at(-1).status, 'unavailable');
});

test('a line without a clip is unavailable when no installed voice speaks the language', t => {
  const engine = fakeSpeech(t, [{ lang: 'en-US' }, { lang: 'zh-TW' }]);
  const states = [];
  const player = new Player((state) => states.push(state), audio());
  player.play('', 'あ');
  assert.equal(states.at(-1).status, 'unavailable');
  assert.equal(engine.spoken.length, 0);
});

test('speech reads with the installed voice for the language', t => {
  const japanese = { lang: 'ja_JP' };
  const engine = fakeSpeech(t, [{ lang: 'en-US' }, japanese]);
  const player = new Player(() => {}, audio());
  player.play('', 'あ');
  assert.equal(engine.spoken.at(-1).voice, japanese);
  player.stop();
});

test('speech that never starts gives up and leaves the line without audio', t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const engine = fakeSpeech(t);
  const states = [];
  const player = new Player((state) => states.push(state), audio());
  player.play('', 'あ');
  t.mock.timers.tick(SPEECH_START_TIMEOUT - 1);
  assert.equal(states.at(-1).status, 'loading');
  t.mock.timers.tick(1);
  assert.equal(states.at(-1).status, 'unavailable');
  assert.equal(engine.cancelled, 2);
});

test('a started line and the next line are not cut off by an earlier start timeout', t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const engine = fakeSpeech(t);
  const states = [];
  const player = new Player((state) => states.push(state), audio());
  player.play('', 'あ');
  engine.spoken.at(-1).onstart();
  t.mock.timers.tick(SPEECH_START_TIMEOUT);
  assert.equal(states.at(-1).status, 'playing');
  player.play('', 'い');
  const second = engine.spoken.at(-1);
  engine.spoken[0].onend();
  t.mock.timers.tick(SPEECH_START_TIMEOUT - 1);
  second.onstart();
  t.mock.timers.tick(SPEECH_START_TIMEOUT);
  assert.equal(states.at(-1).status, 'playing');
  assert.equal(states.at(-1).text, 'い');
});

test('an account without the server clips hears speech instead', t => {
  const engine = fakeSpeech(t);
  const el = audio(); const player = new Player(() => {}, el);
  player.clips = false;
  player.play('kana/a.mp3', 'あ');
  assert.equal(engine.spoken[0].text, 'あ');
  assert.ok(!String(el.src).includes('kana/a.mp3'), 'the clip was requested anyway');
});

test('matchVoice prefers the same region and falls back to the language', () => {
  const voices = [{ lang: 'en-GB' }, { lang: 'en-US' }, { lang: 'ja-JP' }];
  assert.equal(matchVoice(voices, 'en-US'), voices[1]);
  assert.equal(matchVoice(voices, 'en-AU'), voices[0]);
  assert.equal(matchVoice(voices, 'JA-jp'), voices[2]);
  assert.equal(matchVoice(voices, 'ko-KR'), undefined);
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
  const engine = fakeSpeech(t);
  const player = new Player(() => {}, audio());
  player.play('', 'あ', SLOW_RATE);
  assert.equal(engine.spoken.at(-1).rate, SLOW_RATE);
  player.play('', 'あ');
  assert.equal(engine.spoken.at(-1).rate, 1);
  player.stop();
});

test('the speech fallback speaks in the deployment voice', t => {
  const engine = fakeSpeech(t);
  const player = new Player(() => {}, audio());
  player.play('', 'あ');
  assert.equal(engine.spoken.at(-1).lang, 'ja-JP');
  player.voice = 'en-US';
  player.play('', 'apple');
  assert.equal(engine.spoken.at(-1).lang, 'en-US');
  player.stop();
});

test('kanaSpeech maps particle homographs to katakana and preserves other kana', () => {
  assert.equal(kanaSpeech('は'), 'ハ');
  assert.equal(kanaSpeech('へ'), 'ヘ');
  assert.equal(kanaSpeech('あ'), 'あ');
  assert.equal(kanaSpeech('ハ'), 'ハ');
  assert.equal(kanaSpeech(''), '');
});

test('wordSpeech says kana for a Japanese word and the spelling of a word with an IPA reading', () => {
  assert.equal(wordSpeech({ Word: '今日', Reading: 'きょう' }, 'furigana'), 'きょう');
  assert.equal(wordSpeech({ Word: 'テレビ', Reading: '' }, 'furigana'), 'テレビ');
  assert.equal(wordSpeech({ Word: '今日', Reading: 'きょう' }), 'きょう');
  assert.equal(wordSpeech({ Word: 'teacher', Reading: 'ˈtiː.tʃɚ' }, 'ipa'), 'teacher');
});

test('versioned manifest refs keep cache-busting query params when setting Audio src', () => {
  const el = audio();
  const player = new Player(() => {}, el);
  player.play('words/hana.mp3?v=bbbb2222', 'はな');
  assert.equal(el.src, '/ui/static/audio/words/hana.mp3?v=bbbb2222');
});
