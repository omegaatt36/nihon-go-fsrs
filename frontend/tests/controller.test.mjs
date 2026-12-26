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
      const { body = null, signal } = init;
      const response = respond(url, body);
      // An answer that never comes ends only when the caller gives up on it.
      if (response === 'hangs') return new Promise((_, reject) => {
        if (signal.aborted) reject(signal.reason);
        signal.addEventListener('abort', () => reject(signal.reason));
      });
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

test('an answer on a dead connection gives up and can be sent again', async t => {
  const limits = [];
  t.mock.method(AbortSignal, 'timeout', ms => {
    limits.push(ms);
    return hanging ? AbortSignal.abort(new DOMException('too slow', 'TimeoutError')) : new AbortController().signal;
  });
  let hanging = false;
  const ids = [];
  const app = await controller(t, (url, body) => {
    if (url !== '/ui/api/answer') return { payload: { view: 'quiz', data: question } };
    ids.push(body.get('request_id'));
    return hanging ? 'hangs' : { payload: result(true, body.get('picked')) };
  });
  await app.start('/ui/quiz?kind=kana');

  hanging = true;
  await app.answer('あ');
  assert.equal(app.pending, false);
  assert.equal(app.error, app.t('error.network'));
  assert.equal(app.answerToRetry, 'あ');

  hanging = false;
  await app.answer('あ');
  assert.equal(app.screen.view, 'result');
  assert.equal(ids[0], ids[1]);
  assert.equal(app.tally.total, 1);
  assert.ok(limits.every(ms => ms === 15_000), `limits ${limits}`);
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

test('skipping an unplayable sentence keeps the rest of the round to translations', async t => {
  const requests = [];
  const app = await controller(t, url => {
    requests.push(url);
    const listening = requests.length === 1;
    const data = { Direction: listening ? 'listening' : 'zh_ja', PromptAudio: listening, ItemKey: 'ねこです。', Speech: 'ねこです。', Prompt: '', Answer: '是貓。', Options: ['是貓。', '是狗。'], NextHref: '/ui/quiz?kind=sentence&direction=mixed&course=3&lesson=1' };
    return { payload: { view: 'sentence_quiz', data } };
  });
  app.prefs = { autoAudio: false, autoNext: false, sessionLength: 10 };
  await app.startCourseSentences(3, 1);
  await app.skipTechnical();
  assert.equal(requests.length, 2);
  assert.match(requests[0], /direction=mixed/);
  assert.match(requests[1], /kind=sentence&course=3&lesson=1/);
});

test('a textbook\'s words open in the drill the server names for them', async t => {
  const requests = [];
  const app = await controller(t, url => {
    requests.push(url);
    return { payload: { view: 'due_unavailable', data: null } };
  });
  await app.startCourse(3, 2);
  assert.match(requests[0], /kind=vocab&.*course=3&lesson=2$/);
  app.config = { Drills: [{ Kind: 'sentence' }, { Kind: 'lesson_word', CourseWords: true }] };
  await app.startCourse(3, 2, true);
  assert.equal(requests[1], '/ui/api/quiz?kind=lesson_word&direction=mixed&course=3&lesson=2&scope=only');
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

test('a lesson check runs past the session length until its questions run out', async t => {
  const checkHref = '/ui/quiz?kind=checkpoint&course=3&lesson=2&since=1797580000';
  let asked = 0;
  let posted;
  const app = await controller(t, (url, body) => {
    if (url === '/ui/api/answer') return { payload: result(true, body.get('picked')) };
    if (url === '/ui/api/summary') {
      posted = Object.fromEntries(body);
      return { payload: summary };
    }
    if (asked === 3) return { payload: { view: 'due_unavailable', data: null } };
    asked++;
    return { payload: { view: 'quiz', data: { ...question, Hiragana: String(asked), NextHref: checkHref } } };
  });
  app.prefs.sessionLength = 1;
  await app.startLessonCheck(3, 2);
  assert.equal(app.roundLimit, 0);
  for (let i = 0; i < 3; i++) {
    await app.answer(app.screen.data.Answer);
    await app.next();
  }
  assert.equal(app.screen.view, 'summary');
  assert.equal(app.tally.total, 3);
  assert.equal(posted.kind, 'checkpoint');
  assert.equal(posted.since, '1797580000');
  // The round's own start time goes beside the check's, so the summary can tell what the round added.
  assert.ok(Math.abs(Date.now() - Date.parse(posted.round_started)) < 60_000, `round_started = ${posted.round_started}`);
  assert.equal(app.fromPlan, false);
});

test('a mistakes notebook round also runs past the session length', async t => {
  const roundHref = '/ui/quiz?kind=mistakes&since=1797580000';
  let asked = 0;
  let posted;
  const app = await controller(t, (url, body) => {
    if (url === '/ui/api/answer') return { payload: result(true, body.get('picked')) };
    if (url === '/ui/api/summary') {
      posted = Object.fromEntries(body);
      return { payload: summary };
    }
    if (asked === 2) return { payload: { view: 'due_unavailable', data: null } };
    asked++;
    return { payload: { view: 'quiz', data: { ...question, Hiragana: String(asked), NextHref: roundHref } } };
  });
  app.prefs.sessionLength = 1;
  await app.startMistakes();
  assert.equal(app.roundLimit, 0);
  for (let i = 0; i < 2; i++) {
    await app.answer(app.screen.data.Answer);
    await app.next();
  }
  assert.equal(app.screen.view, 'summary');
  assert.equal(app.tally.total, 2);
  assert.equal(posted.kind, 'mistakes');
});

test('autoplay maps kana homographs and keeps particle/cloze results paired with sentence audio', async t => {
  const spoken = [];
  const originalSpeech = Object.getOwnPropertyDescriptor(globalThis, 'speechSynthesis');
  const originalUtterance = Object.getOwnPropertyDescriptor(globalThis, 'SpeechSynthesisUtterance');
  Object.defineProperty(globalThis, 'speechSynthesis', {
    configurable: true,
    value: { cancel() {}, speak(u) { spoken.push(u.text); } },
  });
  Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', {
    configurable: true,
    value: class { constructor(text) { this.text = text; } },
  });
  t.after(() => {
    if (originalSpeech) Object.defineProperty(globalThis, 'speechSynthesis', originalSpeech);
    else delete globalThis.speechSynthesis;
    if (originalUtterance) Object.defineProperty(globalThis, 'SpeechSynthesisUtterance', originalUtterance);
    else delete globalThis.SpeechSynthesisUtterance;
  });

  let nextScreen;
  const app = await controller(t, () => ({ payload: nextScreen }));
  app.prefs.autoAudio = true;

  nextScreen = { view: 'quiz', data: { ...question, Direction: 'listening', PromptAudio: true, Glyph: 'は', Hiragana: 'は', Audio: '' } };
  await app.start('/ui/quiz?kind=kana&direction=listening');
  assert.equal(spoken.at(-1), 'ハ');
  assert.deepEqual(app.audioState, { status: 'loading', audio: '', text: 'ハ', rate: 1 });

  nextScreen = { view: 'result', data: { Correct: true, Picked: 'へ', Glyph: 'へ', Audio: 'kana/he.mp3?v=1', NextHref: '/ui/quiz?kind=kana' } };
  app.listeningReady = true;
  await app.answer('は');
  assert.deepEqual(app.audioState, { status: 'loading', audio: 'kana/he.mp3?v=1', text: 'ヘ', rate: 1 });

  nextScreen = { view: 'particle_quiz', data: { Prompt: '水◯飲む', Answer: 'を', Options: ['を'], Sentence: { Key: '水\tみず', Prefix: '水', Answer: 'を', Suffix: '飲む' }, Word: { Kana: 'みず', Audio: 'word-mizu.mp3' }, NextHref: '/ui/quiz?kind=particle' } };
  await app.start('/ui/quiz?kind=particle');
  nextScreen = { view: 'particle_result', data: { Correct: true, Picked: 'を', Word: { Kana: 'みず', Audio: 'word-mizu.mp3' }, Audio: 'examples/mizu.mp3?v=p1', Speech: '水を飲む', NextHref: '/ui/quiz?kind=particle' } };
  await app.answer('を');
  assert.deepEqual(app.audioState, { status: 'loading', audio: 'examples/mizu.mp3?v=p1', text: '水を飲む', rate: 1 });

  nextScreen = { view: 'cloze_quiz', data: { Prompt: '◯を読む', Answer: '本', Options: ['本'], Sentence: { Key: '本\tほん', Prefix: '', Answer: '本', Suffix: 'を読む' }, Word: { Kana: 'ほん', Audio: 'word-hon.mp3' }, NextHref: '/ui/quiz?kind=cloze' } };
  await app.start('/ui/quiz?kind=cloze');
  nextScreen = { view: 'cloze_result', data: { Correct: true, Picked: '本', Word: { Kana: 'ほん', Audio: 'word-hon.mp3' }, Audio: '', Speech: '本を読む', NextHref: '/ui/quiz?kind=cloze' } };
  await app.answer('本');
  assert.equal(spoken.at(-1), '本を読む');
  assert.deepEqual(app.audioState, { status: 'loading', audio: '', text: '本を読む', rate: 1 });

  nextScreen = { view: 'counter_quiz', data: { Prompt: '6本', Answer: 'ろっぽん', Options: ['ろっぽん'], ItemKey: '6本', NextHref: '/ui/quiz?kind=counter' } };
  await app.start('/ui/quiz?kind=counter');
  nextScreen = { view: 'counter_result', data: { Correct: true, Picked: 'ろっぽん', Audio: 'counters/6hon.mp3?v=c1', NextHref: '/ui/quiz?kind=counter' } };
  await app.answer('ろっぽん');
  assert.deepEqual(app.audioState, { status: 'loading', audio: 'counters/6hon.mp3?v=c1', text: 'ろっぽん', rate: 1 });
});

test('a rejected course keeps the pasted text and only shows the inline error', async t => {
  const data = { Error: 'Check line 1.', Data: '{bad', Courses: [], Guest: false };
  const app = await controller(t, () => ({ status: 422, payload: { view: 'courses', data } }));
  app.screen = { view: 'courses', data: { ...data, Error: '', Data: '' } };
  assert.equal(await app.post('/ui/courses/import', { data: data.Data }), false);
  assert.deepEqual(app.screen, { view: 'courses', data });
  assert.equal(app.error, '');
});

test('an unfinished mock exam guards both browser and header navigation until cleanup', async t => {
  const app = await controller(t, () => ({ payload: { view: 'home', data: {} } }));
  app.screen = { view: 'mock', data: {} };
  const events = new EventTarget();
  window.addEventListener = events.addEventListener.bind(events);
  window.removeEventListener = events.removeEventListener.bind(events);
  window.confirm = () => false;
  location.href = 'https://test/ui/mock?set=n5';
  history.state = { nihongo: { scroll: 42 } };
  const restore = [];
  history.pushState = (state, _, url) => restore.push({ state, url });
  const stopGuard = app.guardMockExit();
  const reloadAllowed = () => events.dispatchEvent(new Event('beforeunload', { cancelable: true }));
  assert.equal(reloadAllowed(), false);
  await app.back();
  assert.equal(app.screen.view, 'mock');
  const examState = history.state;
  history.state = {};
  await app.loadLocation();
  assert.deepEqual(restore, [{ state: examState, url: location.href }]);
  assert.equal(app.screen.view, 'mock');
  stopGuard();
  assert.equal(reloadAllowed(), true);
  await app.back();
  assert.equal(app.screen.view, 'home');
});

test('a restricted role-play link offers Home while a temporary failure can retry', async t => {
  let status = 403;
  const app = await controller(t, url => url === '/ui/api/home'
    ? { payload: { view: 'home', data: {} } }
    : { status, payload: { error: 'Role-play requires Gemini.', user_facing: true } });
  await app.go('/ui/role-play?course=1');
  assert.deepEqual(app.screen, { view: 'restricted', message: 'Role-play requires Gemini.' });
  assert.equal(app.error, '');
  await app.back();
  assert.equal(app.screen.view, 'home');
  app.screen = { view: 'loading' };
  status = 503;
  await app.go('/ui/role-play');
  assert.equal(app.screen.view, 'boot_error');
});

const suggestionOnly = { view: 'review', data: { Sections: [], Suggestions: [{ ID: 42 }] } };

for (const action of ['add', 'dismiss']) {
  test(`a failed ${action} shows an alert even when the notebook only has suggestions`, async t => {
    const requests = [];
    const app = await controller(t, (url, body) => {
      requests.push([url, body.get('id')]);
      return { status: 500, payload: { error: 'Internal Server Error' } };
    });
    app.screen = suggestionOnly;
    await app.answerSuggestion(42, action === 'add');
    assert.deepEqual(requests, [[`/ui/api/suggestions/${action}`, '42']]);
    assert.equal(app.error, app.t('error.server'));
    assert.equal(app.screen.data.Suggestions[0].ID, 42);
  });
}

test('adding the first suggestion refreshes corrections and the practice count', async t => {
  const saved = { ID: 9, RetryHref: '/ui/quiz?kind=sentence&focus=hello' };
  const app = await controller(t, url => url === '/ui/api/review'
    ? { payload: { view: 'review', data: { Sections: [], Corrections: [saved], PracticeCount: 1 } } }
    : { payload: { view: 'suggestion', data: { ID: 9 } } });
  app.screen = suggestionOnly;
  await app.answerSuggestion(42, true);
  assert.deepEqual(app.screen.data.Corrections, [saved]);
  assert.equal(app.screen.data.PracticeCount, 1);
});

test('a failed refresh cannot resubmit an accepted suggestion', async t => {
  const requests = [];
  const app = await controller(t, url => {
    requests.push(url);
    return url === '/ui/api/review'
      ? { status: 500, payload: { error: 'Internal Server Error' } }
      : { payload: { view: 'suggestion', data: { ID: 9 } } };
  });
  app.screen = suggestionOnly;
  await app.answerSuggestion(42, true);
  assert.equal(app.error, app.t('error.server'));
  assert.deepEqual(app.screen.data.Suggestions, []);
  await app.answerSuggestion(42, true);
  assert.deepEqual(requests, ['/ui/api/suggestions/add', '/ui/api/review']);
});

test('a page loading at the same time cannot skip the refresh', async t => {
  const requests = [];
  const saved = { ID: 9, RetryHref: '/ui/quiz?kind=sentence&focus=hello' };
  const app = await controller(t, url => {
    requests.push(url);
    if (url === '/ui/api/review') return { payload: { view: 'review', data: { Sections: [], Corrections: [saved] } } };
    if (url === '/ui/api/suggestions/add') return { payload: { view: 'suggestion', data: { ID: 9 } } };
    return { status: 500, payload: { error: 'Internal Server Error' } };
  });
  app.screen = suggestionOnly;
  const saving = app.answerSuggestion(42, true);
  const leaving = app.go('/ui/home');
  assert.equal(await saving, true);
  await leaving;
  assert.ok(requests.includes('/ui/api/review'), `requests = ${requests}`);
  assert.equal(app.screen.view, 'review');
  assert.deepEqual(app.screen.data.Corrections, [saved]);
});

test('a refresh that finishes after leaving the notebook keeps the new page', async t => {
  const app = await controller(t, url => url === '/ui/api/review'
    ? { payload: { view: 'review', data: { Sections: [], Corrections: [] } } }
    : url === '/ui/api/home'
      ? { payload: { view: 'home', data: {} } }
      : { payload: { view: 'suggestion', data: { ID: 9 } } });
  app.screen = suggestionOnly;
  const saving = app.answerSuggestion(42, true);
  await Promise.resolve();
  const leaving = app.go('/ui/home');
  await Promise.all([saving, leaving]);
  assert.equal(app.screen.view, 'home');
});

test('dismissing a suggestion removes it without requesting a new practice round', async t => {
  const requests = [];
  const app = await controller(t, url => {
    requests.push(url);
    return { payload: { view: 'suggestion', data: { ID: 0 } } };
  });
  app.screen = suggestionOnly;
  await app.answerSuggestion(42, false);
  assert.deepEqual(app.screen.data.Suggestions, []);
  assert.deepEqual(requests, ['/ui/api/suggestions/dismiss']);
});

test('a late suggestion response does not reopen the notebook after leaving it', async t => {
  const app = await controller(t, () => ({ payload: { view: 'suggestion', data: { ID: 9 } } }));
  app.screen = suggestionOnly;
  const saving = app.answerSuggestion(42, true);
  app.screen = { view: 'home', data: {} };
  await saving;
  assert.equal(app.screen.view, 'home');
});

test('a short session runs its steps in turn, passes over an empty one and ends in one summary', async t => {
  const requests = [];
  let totals;
  const app = await controller(t, (url, body) => {
    requests.push(url);
    if (url === '/ui/api/answer') return { payload: result(body.get('picked') === 'あ', body.get('picked')) };
    if (url === '/ui/api/summary') {
      totals = Object.fromEntries(body);
      return { payload: summary };
    }
    if (url.includes('kind=grammar')) return { payload: { view: 'due_unavailable', data: null } };
    return { payload: { view: 'quiz', data: question } };
  });
  const step = (name, href, count) => ({ name, href, count, correct: 0, total: 0, misses: [] });
  await app.startSession([step('Words', '/ui/quiz?kind=kana&set=a', 1), step('Grammar', '/ui/quiz?kind=grammar', 1), step('Review', '/ui/quiz?kind=kana&set=b', 1)]);
  assert.equal(app.guide.index, 0);
  await app.answer('あ');
  await app.next();
  assert.equal(app.screen.view, 'question');
  assert.equal(app.guide.index, 2);
  assert.equal(app.guide.steps[1].skipped, true);
  assert.equal(app.tally.total, 0);
  await app.answer('あ');
  await app.next();
  assert.equal(app.screen.view, 'summary');
  assert.equal(totals.total, '2');
  assert.equal(totals.correct, '2');
  assert.equal(app.guide, undefined);
  assert.deepEqual(app.sessionSteps.map((s) => [s.name, s.correct, s.total]), [['Words', 1, 1], ['Grammar', 0, 0], ['Review', 1, 1]]);
  assert.equal(requests.filter((url) => url === '/ui/api/summary').length, 1);
});

test('leaving a short session mid-step reports the steps answered so far', async t => {
  let totals;
  const app = await controller(t, (url, body) => {
    if (url === '/ui/api/answer') return { payload: result(false, body.get('picked')) };
    if (url === '/ui/api/summary') {
      totals = Object.fromEntries([...body].filter(([key]) => key !== 'miss_kind' && key !== 'miss_direction'));
      return { payload: summary };
    }
    return { payload: { view: 'quiz', data: question } };
  });
  const step = (name, count) => ({ name, href: '/ui/quiz?kind=kana', count, correct: 0, total: 0, misses: [] });
  await app.startSession([step('Words', 3), step('Review', 3)]);
  await app.answer('い');
  await app.back();
  assert.equal(app.screen.view, 'summary');
  assert.equal(totals.total, '1');
  assert.equal(totals.miss_key, 'あ');
  assert.deepEqual(app.sessionSteps.map((s) => s.total), [1, 0]);
  await app.start('/ui/quiz?kind=kana');
  assert.equal(app.sessionSteps, undefined);
});

test('a consumed OTP without a session stops before loading home', async t => {
  const requests = [];
  const app = await controller(t, url => {
    requests.push(url);
    if (url === '/ui/api/auth/otp') return { payload: { authorized: true } };
    return { payload: { view: 'bootstrap', data: { HasSession: false } } };
  });
  app.loggedIn = false;
  await app.signInWithCode('test-code');
  assert.deepEqual(requests, ['/ui/api/auth/otp', '/ui/api/bootstrap']);
  assert.equal(app.loggedIn, false);
  assert.equal(app.pending, false);
  assert.equal(app.screen.view, 'login');
  assert.equal(app.error, app.t('error.auth.cookie'));
});

test('a drill the study app brought runs like a built-in one, under the names the app gave it', async t => {
  const requests = [];
  const asked = { Kind: 'capital', Direction: 'pick', ItemKey: 'fr', Prompt: '法國', Answer: 'Paris', Options: ['Paris', 'Lyon'], NextHref: '/ui/quiz?kind=capital' };
  const app = await controller(t, (url, body) => {
    requests.push(body ? Object.fromEntries(body) : url);
    if (url === '/ui/api/answer') return { payload: { view: 'choice_result', data: { Kind: 'capital', Correct: false, Picked: 'Lyon', Answer: 'Paris', NextHref: '/ui/quiz?kind=capital' } } };
    return { payload: { view: 'choice_quiz', data: asked } };
  });
  app.config = { Drills: [{ Kind: 'sentence' }, { Kind: 'capital', Title: '首都', TitleEN: 'Capitals', Hint: '選出首都。', HintEN: 'Pick the capital.', Badge: '都' }] };
  app.prefs = { ...app.prefs, reviewOff: ['sentence'], locale: 'zh-TW' };
  assert.equal(app.kindTitle('capital'), '首都');
  assert.equal(app.appDrillHint('capital'), '選出首都。');
  app.prefs = { ...app.prefs, locale: 'en' };
  assert.equal(app.kindTitle('capital'), 'Capitals');
  assert.equal(app.kindTitle('sentence'), app.t('kind.sentence'));
  assert.equal(app.appDrillHint('sentence'), '');
  assert.equal(app.reviewHref, '/ui/quiz?kind=due&only=capital');

  await app.startDrill('capital');
  assert.equal(app.screen.kind, 'capital');
  await app.answer('Lyon');
  assert.equal(app.screen.kind, 'capital');
  await app.next();
  assert.equal(requests[0], '/ui/api/quiz?kind=capital&direction=mixed');
  assert.equal(requests[1].kind, 'capital');
  assert.equal(requests[1].key, 'fr');
  assert.equal(requests[2], '/ui/api/quiz?kind=capital&focus=fr&set=all', 'a miss comes back in the same round');
});

test('an answer that can be typed is typed only when the learner\'s settings say so', async t => {
  const asked = { Kind: 'capital', Direction: 'pick', ItemKey: 'fr', Prompt: '法國', Answer: 'Paris', Options: ['Paris', 'Lyon'], NextHref: '/ui/quiz?kind=capital' };
  let typable = true;
  const answers = [];
  const app = await controller(t, (url, body) => {
    if (url === '/ui/api/answer') { answers.push(body.get('input')); return { payload: { view: 'choice_result', data: { Correct: true, Picked: 'paris', Answer: 'Paris', NextHref: '' } } }; }
    return { payload: { view: 'choice_quiz', data: { ...asked, Typable: typable } } };
  });
  await app.start('/ui/quiz?kind=capital');
  assert.equal(app.screen.typed, false);
  app.settings.app_drills.capital = { direction: 'mixed', input: 'type' };
  await app.start('/ui/quiz?kind=capital');
  assert.equal(app.screen.typed, true);
  await app.answer('paris');
  assert.deepEqual(answers, ['type']);
  typable = false;
  await app.start('/ui/quiz?kind=capital');
  assert.equal(app.screen.typed, false, 'a listening question stays a choice');
});

test('a word met for the first time is shown before digits can answer it', async t => {
  const answers = [];
  const app = await controller(t, (url, body) => {
    if (url === '/ui/api/answer') { answers.push(body.get('picked')); return { payload: result(true, body.get('picked')) }; }
    return { payload: { view: 'quiz', data: { ...question, First: true } } };
  });
  if (!('HTMLElement' in globalThis)) {
    globalThis.HTMLElement = class {};
    t.after(() => { delete globalThis.HTMLElement; });
  }
  await app.start('/ui/quiz?kind=kana');
  assert.equal(app.learning, true);
  app.handleKey({ key: '1', target: null });
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual(answers, []);
  app.learning = false;
  app.handleKey({ key: '1', target: null });
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual(answers, ['あ']);
});

test('learning more today starts the drill the daily limit stopped', async t => {
  const requests = [];
  let more = false;
  const app = await controller(t, (url, body) => {
    requests.push(`${body ? 'POST' : 'GET'} ${url}`);
    if (url === '/ui/api/daily-plan/more') {
      more = true;
      return { payload: { view: 'home', data: {} } };
    }
    return { payload: more ? { view: 'quiz', data: question } : { view: 'plan_unavailable', data: { More: 5, Paused: false } } };
  });
  await app.start('/ui/quiz?kind=kana', 'push', 3);
  assert.deepEqual({ ...app.screen }, { view: 'unavailable', reason: 'plan', data: { More: 5, Paused: false } });

  const seen = [];
  const running = app.learnMoreToday();
  for (let i = 0; i < 20; i++) { seen.push(app.screen.view); await Promise.resolve(); }
  await running;
  assert.ok(!seen.includes('home'), 'the home screen flashed by before the question');
  assert.equal(app.screen.view, 'question');
  assert.equal(app.roundLimit, 3, 'the round lost its length');
  assert.deepEqual(requests, ['GET /ui/api/quiz?kind=kana', 'POST /ui/api/daily-plan/more', 'GET /ui/api/quiz?kind=kana']);
});

test('a failed request for more leaves the choice on screen', async t => {
  const app = await controller(t, url => url === '/ui/api/daily-plan/more'
    ? { status: 500, payload: { error: 'failed to save daily plan' } }
    : { payload: { view: 'plan_unavailable', data: { More: 5, Paused: false } } });
  await app.start('/ui/quiz?kind=kana');
  await app.learnMoreToday();
  assert.equal(app.screen.view, 'unavailable');
  assert.ok(app.error);
  assert.equal(app.pending, false);
});

test('learning more from Home stays on Home where the learner was', async t => {
  const app = await controller(t, () => ({ payload: { view: 'home', data: { MoreNewItems: 0 } } }));
  const scrolled = [];
  window.scrollY = 420;
  window.scrollTo = (_, y) => scrolled.push(y);
  await app.go('/ui/home');
  await app.learnMoreToday();
  assert.equal(app.screen.view, 'home');
  assert.equal(scrolled.at(-1), 420);
});

test('a pasted text opens once it is saved, and a rejected one leaves the page and says why', async t => {
  globalThis.FormData = class { constructor(form) { return Object.entries(form); } };
  const requests = [];
  let saved = { status: 422, payload: { error: '請貼上日文文章。' } };
  const list = { view: 'reading', data: { Feed: { Source: { ID: 'own' } }, Article: null } };
  const app = await controller(t, url => {
    requests.push(url);
    return url.endsWith('/reading/own') ? saved : { payload: { view: 'reading', data: { ...list.data, Article: { ID: 'own-3' } } } };
  });
  app.screen = list;
  const submit = () => app.saveText({ preventDefault() {}, currentTarget: { text: '朝です。' } });

  assert.equal(await submit(), false);
  assert.equal(app.error, '請貼上日文文章。');
  assert.deepEqual(app.screen, list);

  saved = { payload: { view: 'own_text', data: { ID: 'own-3' } } };
  assert.equal(await submit(), true);
  assert.equal(app.screen.data.Article.ID, 'own-3');
  assert.match(requests.at(-1), /source=own&id=own-3/);
});
