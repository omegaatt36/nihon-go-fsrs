import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { compileModule } from 'svelte/compiler';

const controllerURL = new URL('../src/lib/controller.svelte.ts', import.meta.url);
let instance = 0;

async function controller(t, respond) {
  const originals = new Map();
  const globals = {
    Audio: class { src = ''; pause() {} async play() {} },
    window: { scrollY: 0, scrollTo() {} },
    location: { pathname: '/ui/home', search: '' },
    history: { state: {}, replaceState() {}, pushState() {} },
    fetch: async (url, init) => {
      const { body = null } = init;
      const response = respond(url, body);
      return new Response(JSON.stringify(response.payload), { status: response.status ?? 200 });
    },
  };
  for (const [key, value] of Object.entries(globals)) {
    originals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
  }
  t.after(() => {
    for (const [key, descriptor] of originals) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor);
      else delete globalThis[key];
    }
  });
  const source = stripTypeScriptTypes(readFileSync(controllerURL, 'utf8'));
  const compiled = compileModule(source, { filename: 'controller.svelte.ts', generate: 'client' }).js.code;
  const code = compiled.replace(/from '([^']+)'/g, (_, specifier) => {
    const url = specifier.startsWith('.') ? new URL(specifier, controllerURL).href : import.meta.resolve(specifier);
    return `from '${url}'`;
  });
  const { app } = await import(`data:text/javascript;base64,${Buffer.from(`${code}\n// instance ${instance++}`).toString('base64')}`);
  app.loggedIn = true;
  app.prefs = { autoAudio: false, autoNext: false, sessionLength: 1 };
  return app;
}

const question = { Mode: 'hiragana', Direction: 'forward', Hiragana: 'あ', Prompt: 'a', Answer: 'あ', Options: ['あ', 'い'], NextHref: '/ui/quiz?kind=kana' };
const result = (correct, picked) => ({ view: 'result', data: { Correct: correct, Picked: picked, NextHref: '/ui/quiz?kind=kana' } });
const summary = { view: 'summary', data: { Correct: 0, Total: 1, Missed: [], AgainHref: '/ui/quiz' } };

test('the hiragana starter uses beginner options while the kana drill keeps its saved options', async t => {
  const requests = [];
  const app = await controller(t, url => {
    const params = new URL(url, 'http://test').searchParams;
    requests.push(Object.fromEntries(params));
    return { payload: { view: 'quiz', data: question } };
  });
  const savedKana = { mode: 'katakana', direction: 'listening', set: 'gaikoku', input: 'type' };
  app.settings.kana = { ...savedKana };

  await app.startHiragana();
  await app.startDrill('kana');

  assert.deepEqual(requests, [
    { kind: 'kana', mode: 'hiragana', direction: 'forward', set: 'seion', input: 'choice' },
    { kind: 'kana', ...savedKana },
  ]);
  assert.deepEqual(app.settings.kana, savedKana);
});

test('a last-question miss is retried once before the round summary', async t => {
  const requests = [];
  const app = await controller(t, (url, body) => {
    requests.push({ url, body });
    if (url === '/ui/api/answer') return { payload: result(false, body.get('picked')) };
    if (url === '/ui/api/summary') return { payload: summary };
    return { payload: { view: 'quiz', data: question } };
  });
  await app.start('/ui/quiz?kind=kana');
  await app.answer('い');
  assert.equal(app.roundDone, false);
  await app.next();
  assert.equal(app.screen.view, 'question');
  assert.equal(app.isRetry, true);
  assert.match(requests.at(-1).url, /focus=/);
  await app.answer('い');
  assert.deepEqual(app.tally, { total: 1, correct: 0, streak: 0 });
  assert.equal(requests.at(-1).body.get('retry'), '1');
  await app.next();
  assert.equal(app.screen.view, 'summary');
});

test('failed submission keeps its ID and chosen answer for an explicit retry', async t => {
  const answers = [];
  const app = await controller(t, (url, body) => {
    if (url === '/ui/api/answer') {
      answers.push(body);
      if (answers.length === 1) return { status: 500, payload: { error: 'failed to save answer' } };
      return { payload: result(true, body.get('picked')) };
    }
    return { payload: { view: 'quiz', data: question } };
  });
  await app.start('/ui/quiz?kind=kana');
  await app.answer('あ');
  assert.equal(app.screen.view, 'question');
  assert.equal(app.answerToRetry, 'あ');
  assert.equal(app.tally.total, 0);
  await app.answer('い');
  assert.equal(answers.length, 1);
  await app.answer('あ');
  assert.ok(answers[0].get('request_id'));
  assert.equal(answers[0].get('request_id'), answers[1].get('request_id'));
  assert.equal(app.tally.total, 1);
});

test('unheard listening cannot be graded and technical skip sends no answer', async t => {
  const requests = [];
  const app = await controller(t, (url, body) => {
    requests.push({ url, body });
    return { payload: { view: 'quiz', data: { ...question, Direction: 'listening', PromptAudio: true, Audio: 'missing.mp3' } } };
  });
  await app.start('/ui/quiz?kind=kana&direction=listening');
  await app.answer('い');
  assert.equal(requests.length, 1);
  await app.skipTechnical();
  assert.equal(requests.length, 2);
  assert.equal(requests.some(({ url }) => url === '/ui/api/answer'), false);
  assert.equal(app.tally.total, 0);
});

test('an all-wrong round terminates after first attempts and one retry per missed card', async t => {
  let generated = 0;
  let submitted = 0;
  let totals;
  const app = await controller(t, (url, body) => {
    if (url === '/ui/api/answer') {
      submitted++;
      return { payload: result(false, body.get('picked')) };
    }
    if (url === '/ui/api/summary') {
      totals = Object.fromEntries(body);
      return { payload: summary };
    }
    const focus = new URL(url, 'http://test').searchParams.get('focus');
    return { payload: { view: 'quiz', data: { ...question, Hiragana: focus || String(++generated) } } };
  });
  app.prefs.sessionLength = 10;
  await app.start('/ui/quiz?kind=kana');
  for (let steps = 0; app.screen.view !== 'summary' && steps < 40; steps++) {
    if (app.screen.view === 'question') await app.answer('い');
    else await app.next();
  }
  assert.equal(app.screen.view, 'summary');
  assert.equal(submitted, 20);
  assert.equal(totals.total, '10');
  assert.equal(totals.correct, '0');
});

test('ambiguous listening submission cannot be bypassed with a technical skip', async t => {
  const requests = [];
  const app = await controller(t, (url, body) => {
    requests.push({ url, body });
    if (url === '/ui/api/answer') return { status: 500, payload: { error: 'failed to save answer' } };
    return { payload: { view: 'quiz', data: { ...question, Direction: 'listening', PromptAudio: true, Audio: 'a.mp3' } } };
  });
  await app.start('/ui/quiz?kind=kana&direction=listening');
  app.listeningReady = true;
  await app.answer('あ');
  assert.equal(app.answerToRetry, 'あ');
  const displayed = app.screen;
  await app.skipTechnical();
  assert.equal(requests.length, 2);
  assert.equal(app.screen, displayed);
  assert.equal(app.answerToRetry, 'あ');
  assert.equal(app.tally.total, 0);
});

test('technical due skip excludes the stored card identity for the rest of the round only', async t => {
  const requests = [];
  const skipped = JSON.stringify(['kana', 'katakana:listening', 'あ']);
  const app = await controller(t, (url, body) => {
    requests.push({ url, body });
    if (url === '/ui/api/answer') return { payload: result(true, body.get('picked')) };
    const excludes = new URL(url, 'http://test').searchParams.getAll('skip');
    const data = excludes.includes(skipped)
      ? { ...question, Hiragana: 'い', Direction: 'forward' }
      : { ...question, Mode: 'katakana', Direction: 'listening', PromptAudio: true, Audio: 'missing.mp3' };
    return { payload: { view: 'quiz', data: { ...data, FromDueQueue: true, NextHref: '/ui/quiz?kind=due' } } };
  });
  app.prefs.sessionLength = 10;
  await app.start('/ui/quiz?kind=due');
  await app.skipTechnical();
  assert.deepEqual(new URL(requests.at(-1).url, 'http://test').searchParams.getAll('skip'), [skipped]);
  assert.equal(app.screen.data.Hiragana, 'い');
  assert.equal(requests.some(({ url }) => url === '/ui/api/answer'), false);
  assert.equal(app.tally.total, 0);
  await app.answer('あ');
  await app.next();
  assert.deepEqual(new URL(requests.at(-1).url, 'http://test').searchParams.getAll('skip'), [skipped]);
  await app.start('/ui/quiz?kind=due');
  assert.deepEqual(new URL(requests.at(-1).url, 'http://test').searchParams.getAll('skip'), []);
});

test('a round ends after 100 technical due skips without exceeding the exclusion limit', async t => {
  let generated = 0;
  let answers = 0;
  const app = await controller(t, (url) => {
    if (url === '/ui/api/answer') answers++;
    if (url === '/ui/api/summary') return { payload: summary };
    assert.ok(new URL(url, 'http://test').searchParams.getAll('skip').length <= 100);
    return { payload: { view: 'quiz', data: { ...question, Hiragana: String(++generated), Direction: 'listening', FromDueQueue: true, NextHref: '/ui/quiz?kind=due' } } };
  });
  await app.start('/ui/quiz?kind=due');
  for (let i = 0; i < 100; i++) await app.skipTechnical();
  assert.equal(app.screen.view, 'summary');
  assert.equal(app.tally.total, 0);
  assert.equal(answers, 0);
  assert.match(app.error, /100/);
});

test('a short daily round never changes the length of the next regular round', async t => {
  const app = await controller(t, () => ({ payload: { view: 'quiz', data: question } }));
  app.prefs.sessionLength = 10;
  await app.start('/ui/quiz?kind=kana', 'push', 2);
  assert.equal(app.roundLimit, 2);
  assert.equal(app.prefs.sessionLength, 10);
  await app.startHiragana();
  assert.equal(app.roundLimit, 10);
});
