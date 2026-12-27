import { test } from 'node:test';
import assert from 'node:assert/strict';
import { controller, held, openTab, telegramApp } from './controller-tab.mjs';

const HREF = '/ui/quiz?kind=kana';
const ROUND = 'nihongo_round_v1:7';
const question = (Hiragana, more) => ({ view: 'quiz', data: { Mode: 'hiragana', Direction: 'forward', Hiragana, Prompt: 'a', Answer: 'right', Options: ['right', 'wrong', 'other'], NextHref: HREF, ...more } });
const due = (Hiragana) => question(Hiragana, { FromDueQueue: true, Direction: 'listening', PromptAudio: true, NextHref: '/ui/quiz?kind=due' });
const graded = ({ body }) => ({ view: 'result', data: { Correct: body.get('picked') === 'right', Picked: body.get('picked'), NextHref: HREF } });
const failed = { status: 500, payload: { error: 'Internal Server Error' } };

/** A server that asks a new kana every time, and a missed one again when the round names it. */
function practice(more = {}) {
  let asked = 0;
  return {
    '/ui/api/quiz': ({ call }) => question(new URLSearchParams(call.split('?')[1]).get('focus') ?? `kana-${++asked}`),
    '/ui/api/answer': graded,
    ...more,
  };
}

test('a round is kept from its first answer, and a reload goes on from there', async t => {
  let stored;
  await t.test('answering', async t => {
    const { app, local } = await openTab(t, '/ui/home', { replies: practice() });
    await app.start(HREF, 'push', 4);
    assert.equal(local.get(ROUND), undefined, 'a round nobody answered is not worth coming back to');
    assert.equal(app.unfinished, undefined);
    await app.answer('right');
    await app.next();
    await app.answer('wrong');
    assert.deepEqual(app.tally, { total: 2, correct: 1, streak: 0 });
    assert.equal(app.unfinished.url, HREF);
    stored = Object.fromEntries(local);
  });
  await t.test('after a reload', async t => {
    const { app, calls, local, entries } = await openTab(t, HREF, { replies: practice(), stored });
    assert.deepEqual(calls(), ['GET /bootstrap', 'GET /quiz?kind=kana']);
    assert.deepEqual(app.tally, { total: 2, correct: 1, streak: 0 });
    assert.equal(app.roundLimit, 4, 'the plan\'s length was lost');
    assert.equal(entries.length, 1);
    for (let i = 0; i < 2; i++) { await app.answer('right'); await app.next(); }
    assert.equal(app.isRetry, true, 'the miss from before the reload still comes back');
    assert.equal(app.screen.data.Hiragana, 'kana-2');
    await app.answer('right');
    await app.next();
    assert.equal(app.screen.view, 'summary');
    assert.equal(app.tally.total, 4);
    assert.equal(app.fromPlan, true);
    assert.equal(local.get(ROUND), undefined);
    assert.equal(app.unfinished, undefined);
  });
  await t.test('opening another drill starts that one', async t => {
    const { app, calls, local } = await openTab(t, '/ui/quiz?kind=vocab', { replies: practice(), stored });
    assert.deepEqual(calls(), ['GET /bootstrap', 'GET /quiz?kind=vocab']);
    assert.equal(app.tally.total, 0);
    assert.equal(app.roundLimit, 10);
    assert.equal(local.get(ROUND), undefined, 'the new round takes the old one\'s place');
  });
  await t.test('from home', async t => {
    const tab = await openTab(t, '/ui/home', { replies: practice(), stored });
    const { app, requests, calls } = tab;
    calls();
    assert.equal(await app.resumeRound(), true);
    assert.deepEqual(calls(), ['GET /quiz?kind=kana']);
    assert.equal(tab.address, HREF);
    assert.equal(app.tally.total, 2);
    await app.go('/ui/home');
    calls();
    await app.finishRound();
    const { body } = requests[0];
    assert.deepEqual(calls(), ['POST /summary']);
    assert.deepEqual([body.get('kind'), body.get('total'), body.get('correct')], ['kana', '2', '1']);
    assert.equal(body.get('round_started'), JSON.parse(stored[ROUND]).started);
    assert.deepEqual([body.get('miss_kind'), body.get('miss_key'), body.get('miss_direction')], ['kana', 'kana-2', 'forward']);
    assert.equal(app.unfinished, undefined);
  });
  await t.test('a round another tab finished meanwhile', async t => {
    const { app, calls, local } = await openTab(t, '/ui/home', { replies: practice(), stored });
    assert.ok(app.unfinished);
    local.delete(ROUND);
    calls();
    assert.equal(await app.resumeRound(), false);
    await app.finishRound();
    assert.deepEqual(calls(), []);
    assert.equal(app.unfinished, undefined, 'home must stop offering it');
  });
});

test('a round whose last answer was in before it was left resumes at its summary', async t => {
  let stored;
  await t.test('answering', async t => {
    const { app, local } = await openTab(t, '/ui/home', { replies: practice() });
    await app.start(HREF, 'push', 1);
    await app.answer('right');
    stored = Object.fromEntries(local);
  });
  await t.test('resuming', async t => {
    const { app, calls } = await openTab(t, '/ui/home', { replies: practice(), stored });
    calls();
    await app.resumeRound();
    assert.deepEqual(calls(), ['POST /summary']);
  });
});

test('a short session is picked up at the step it was left on', async t => {
  const step = (name, count) => ({ name, href: HREF, count, correct: 0, total: 0, misses: [] });
  let stored;
  await t.test('finishing the first step', async t => {
    const { app, calls, local } = await openTab(t, '/ui/home', { replies: practice() });
    calls();
    await app.startSession([]);
    assert.deepEqual(calls(), [], 'a session with no steps never starts');
    await app.startSession([step('Words', 1), step('Review', 2)]);
    await app.answer('right');
    await app.next();
    assert.equal(app.guide.index, 1);
    stored = Object.fromEntries(local);
  });
  await t.test('after a reload', async t => {
    const { app, requests } = await openTab(t, HREF, { replies: practice(), stored });
    assert.equal(app.guide.index, 1);
    assert.equal(app.roundLimit, 2);
    assert.equal(app.tally.total, 0);
    await app.back();
    assert.equal(app.screen.view, 'summary', 'the finished step is worth a summary');
    assert.equal(requests.at(-1).body.get('total'), '1');
    assert.ok(requests.at(-1).body.get('round_started'));
    assert.deepEqual(app.sessionSteps.map(({ total }) => total), [1, 0]);
    assert.equal(app.guide, undefined);
    await app.startSession([step('Words', 1)]);
    assert.equal(app.sessionSteps, undefined);
  });
});

test('a card skipped because it cannot play stays out after a reload', async t => {
  let stored;
  const replies = { '/ui/api/quiz': ({ call }) => due(call.includes('skip=') ? 'い' : 'あ'), '/ui/api/answer': graded };
  const skips = (request) => new URLSearchParams(request.call.split('?')[1]).getAll('skip');
  await t.test('skipping', async t => {
    const { app, local } = await openTab(t, '/ui/quiz?kind=due', { replies });
    await app.skipTechnical();
    app.listeningReady = true;
    await app.answer('right');
    stored = Object.fromEntries(local);
  });
  await t.test('after a reload', async t => {
    const { app, requests } = await openTab(t, '/ui/home', { replies, stored });
    await app.resumeRound();
    assert.deepEqual(skips(requests.at(-1)), [JSON.stringify(['kana', 'listening', 'あ'])]);
  });
});

test('a round whose summary fails to load is not lost', async t => {
  const { app, server, local } = await openTab(t, HREF, { replies: practice({ '/ui/api/summary': failed }) });
  await app.answer('right');
  await app.end();
  assert.equal(app.screen.view, 'result');
  assert.equal(app.error, app.t('error.server'));
  assert.ok(local.get(ROUND));
  assert.ok(app.unfinished);
  delete server.replies['/ui/api/summary'];
  await app.end();
  assert.equal(app.screen.view, 'summary');
  assert.equal(app.fromPlan, false);
});

test('a missed card that fails to load is asked again', async t => {
  const { app, server } = await openTab(t, '/ui/home', { replies: practice() });
  await app.start(HREF, 'push', 1);
  await app.answer('wrong');
  assert.equal(app.retryQueued, true);
  const ask = server.replies['/ui/api/quiz'];
  server.replies['/ui/api/quiz'] = failed;
  await app.next();
  assert.equal(app.screen.view, 'result');
  assert.equal(app.isRetry, false);
  server.replies['/ui/api/quiz'] = ask;
  await app.next();
  assert.equal(app.isRetry, true);
  assert.equal(app.screen.data.Hiragana, 'kana-1');
  await app.answer('wrong');
  assert.equal(app.retryQueued, false, 'a card comes back once');
  assert.equal(app.tally.total, 1);
  await app.start(HREF);
  assert.equal(app.isRetry, false);
});

test('a drill with nothing to ask says so and shows no summary', async t => {
  for (const [view, reason] of [['due_unavailable', 'due'], ['vocab_unavailable', 'vocab'], ['kanji_unavailable', 'kanji'], ['conjugation_unavailable', 'conjugation']]) {
    await t.test(reason, async t => {
      const { app, calls } = await openTab(t, HREF, { replies: { '/ui/api/quiz': { view, data: null } } });
      assert.deepEqual({ ...app.screen }, { view: 'unavailable', reason });
      calls();
      await app.next();
      assert.deepEqual(calls(), ['GET /quiz?kind=kana']);
    });
  }
});

test('a second tap on an answer or on Next sends nothing more', async t => {
  const slow = held(graded({ body: new URLSearchParams({ picked: 'right' }) }));
  const { app, server, calls } = await openTab(t, HREF, { replies: practice({ '/ui/api/answer': slow.reply }) });
  calls();
  const answering = app.answer('right');
  await app.answer('right');
  await app.next();
  await app.start(HREF);
  await app.end();
  assert.equal(await app.resumeRound(), false);
  slow.release();
  await answering;
  assert.deepEqual(calls(), ['POST /answer']);
  assert.equal(app.tally.total, 1);
  assert.equal(server.session, true);
  await app.answer('right');
  assert.deepEqual(calls(), [], 'a result takes no answer');
});

test('nothing is sent while the learner is still composing a typed answer', async t => {
  const { app, calls } = await openTab(t, HREF, { replies: practice() });
  calls();
  app.composing = true;
  await app.answer('right');
  assert.deepEqual(calls(), []);
  app.composing = false;
  await app.answer('right');
  assert.deepEqual(calls(), ['POST /answer']);
});

test('questions that are typed say so to the server', async t => {
  const word = { Kanji: '水', Kana: 'みず' };
  const cases = [
    { view: 'type_kana', typed: true },
    { view: 'type_vocab', data: { Word: word }, typed: true },
    { view: 'cloze_quiz', data: { Word: word, Input: 'type' }, typed: true },
    { view: 'cloze_quiz', data: { Word: word, Input: 'choice' }, typed: false },
    { view: 'quiz', data: { Input: 'type' }, typed: false },
  ];
  for (const { view, data, typed } of cases) {
    await t.test(`${view} ${data?.Input ?? ''}`, async t => {
      const { app, requests } = await openTab(t, HREF, { replies: { '/ui/api/quiz': { ...question('あ', data), view }, '/ui/api/answer': graded } });
      assert.equal(app.screen.typed, typed);
      await app.answer('right');
      assert.equal(requests.at(-1).body.get('input'), typed ? 'type' : 'choice');
      assert.equal(app.screen.typed, typed);
    });
  }
});

test('a listening question can be answered once it has been heard', async t => {
  const { app, audio, calls, settle } = await openTab(t, '/ui/quiz?kind=due', {
    account: { Preferences: { Prefs: { autoAudio: true, sessionLength: 10 } } },
    replies: { '/ui/api/quiz': { ...due('あ'), data: { ...due('あ').data, Audio: 'a.mp3' } }, '/ui/api/answer': graded },
  });
  assert.match(audio.src, /a\.mp3$/);
  assert.equal(app.listeningReady, false);
  audio.onplaying();
  assert.equal(app.listeningReady, false);
  audio.onended();
  assert.equal(app.listeningReady, true);
  audio.onerror();
  assert.equal(app.listeningReady, false, 'a clip that broke was not heard');
  audio.onended();
  app.play('', 'あ');
  assert.equal(app.audioState.status, 'unavailable');
  assert.equal(app.listeningReady, false);
  app.play('a.mp3');
  audio.onended();
  calls();
  await app.answer('right');
  assert.deepEqual(calls(), ['POST /answer']);
  await app.next();
  await settle();
  assert.equal(app.listeningReady, false, 'the next question has not been heard');
});

test('sounds play by themselves only when the learner wants them to', async t => {
  const heard = { ...question('水', { First: true, Word: { Kanji: '水', Kana: 'みず', Audio: 'mizu.mp3' }, PromptAudio: true }), view: 'vocab_quiz' };
  for (const autoAudio of [true, false]) {
    await t.test(autoAudio ? 'on' : 'off', async t => {
      const { app, audio } = await openTab(t, '/ui/quiz?kind=vocab', { account: { Preferences: { Prefs: { autoAudio, sessionLength: 10 } } }, replies: { '/ui/api/quiz': heard } });
      assert.equal(app.learning, true);
      assert.equal(audio.src, autoAudio ? '/ui/static/audio/mizu.mp3' : '');
    });
  }
  await t.test('an account without recorded clips', async t => {
    const { app, audio } = await openTab(t, '/ui/quiz?kind=vocab', {
      bootstrap: { ClipsEnabled: false }, account: { Preferences: { Prefs: { autoAudio: true, sessionLength: 10 } } }, replies: { '/ui/api/quiz': heard },
    });
    assert.equal(audio.src, '');
    assert.equal(app.audioState.text, 'みず');
  });
});

test('the first touch lets the page make sounds, and leaving the page stops them', async t => {
  const { app, audio, window, document } = await openTab(t, '/ui/home');
  window.dispatchEvent(new Event('pointerdown'));
  assert.match(audio.src, /^data:audio/, 'phones play nothing that no touch has allowed');
  app.play('a.mp3');
  document.hidden = true;
  document.dispatchEvent(new Event('visibilitychange'));
  assert.equal(app.audioState.status, 'idle');
});

test('a line without a clip is read by a voice of the language being learned', async t => {
  const spoken = [];
  const fakes = { speechSynthesis: { cancel() {}, speak: (utterance) => { spoken.push([utterance.lang, utterance.text]); } }, SpeechSynthesisUtterance: class { constructor(text) { this.text = text; } } };
  for (const [key, value] of Object.entries(fakes)) {
    Object.defineProperty(globalThis, key, { configurable: true, value });
    t.after(() => { delete globalThis[key]; });
  }
  const { app, server, audio } = await openTab(t, '/ui/home', { bootstrap: { Language: { Target: 'en', SpeechVoice: 'en-GB' } } });
  app.play('', 'went');
  app.switchAccount();
  server.account = { UserID: '8', ClipsEnabled: false };
  await app.signInAsGuest();
  app.play('went.mp3', 'went');
  assert.deepEqual(spoken, [['en-GB', 'went'], ['en-GB', 'went']]);
  assert.equal(audio.src, '', 'this account may not play the clips');
  app.stopAudio();
});

test('opening another page stops the sound', async t => {
  const { app } = await openTab(t, '/ui/home');
  app.play('a.mp3');
  assert.equal(app.audioState.status, 'loading');
  await app.go('/ui/stats');
  assert.equal(app.audioState.status, 'idle');
});

test('Telegram buzzes for a right answer and differently for a wrong one', async t => {
  const tg = telegramApp();
  const { app } = await openTab(t, HREF, { telegram: tg, replies: practice() });
  await app.answer('right');
  await app.next();
  await app.answer('wrong');
  assert.deepEqual(tg.felt, ['success', 'error']);
});

test('a fixed round shows the length the server gives it', async t => {
  let asked = 0;
  const { app } = await openTab(t, '/ui/home', {
    replies: practice({ '/ui/api/quiz': ({ call }) => ({ payload: question(String(++asked), { NextHref: call.replace('GET ', '/ui') }), roundTotal: call.includes('mistakes') ? 7 : 3 }) }),
  });
  assert.equal(app.roundBarLimit, 10);
  await app.startMistakes();
  assert.equal(app.roundLimit, 0);
  assert.equal(app.roundBarLimit, 7);
  await app.start(HREF);
  assert.equal(app.roundBarLimit, 10, 'an ordinary round keeps the learner\'s own length');
  await app.go('/ui/stats');
  assert.equal(app.inDrill, false);
});

test('today\'s plan for the summary is the home page, or nothing when it cannot be read', async t => {
  const { app, server } = await openTab(t, '/ui/stats', { replies: { '/ui/api/home': { view: 'home', data: { Plan: { Goal: 5 } } } } });
  assert.deepEqual(await app.planToday(), { Plan: { Goal: 5 } });
  assert.equal(app.screen.view, 'stats');
  server.replies['/ui/api/home'] = { view: 'stats', data: {} };
  assert.equal(await app.planToday(), undefined);
  server.replies['/ui/api/home'] = failed;
  assert.equal(await app.planToday(), undefined);
  assert.equal(app.error, '');
});

/** Presses a key on the page, or in target when a control has the focus. */
function press(window, key, more = {}) {
  const event = Object.assign(new Event('keydown', { cancelable: true }), { key, ...more });
  window.dispatchEvent(event);
  return event;
}

test('digits pick an answer and Enter moves on', async t => {
  const { app, window, requests, calls, settle } = await openTab(t, HREF, { replies: practice() });
  calls();
  for (const key of ['4', '0', '5', 'a', 'Enter']) press(window, key);
  for (const held of ['ctrlKey', 'metaKey', 'altKey', 'isComposing']) press(window, '2', { [held]: true });
  await settle();
  assert.deepEqual(calls(), []);
  press(window, '2');
  await settle();
  assert.equal(app.screen.view, 'result');
  assert.equal(app.screen.data.Picked, 'wrong');
  assert.equal(requests[0].body.get('picked'), 'wrong');
  calls();
  press(window, '1');
  press(window, 'Enter', { ctrlKey: true });
  await settle();
  assert.deepEqual(calls(), []);
  assert.equal(press(window, 'Enter').defaultPrevented, true);
  await settle();
  assert.deepEqual(calls(), ['GET /quiz?kind=kana']);
});

test('keys leave typed, written and ordered answers alone', async t => {
  const cases = [
    { name: 'typed', reply: { ...question('あ'), view: 'type_kana' } },
    { name: 'written kana', reply: question('あ', { Direction: 'writing' }) },
    { name: 'written kanji', reply: { ...question('', { ItemKey: '水', Direction: 'write' }), view: 'kanji_quiz' } },
    { name: 'sentence order', reply: { ...question('', { ItemKey: 'x' }), view: 'order_quiz' } },
  ];
  for (const { name, reply } of cases) {
    await t.test(name, async t => {
      const { app, window, calls, settle } = await openTab(t, HREF, { replies: { '/ui/api/quiz': reply } });
      assert.equal(app.screen.view, 'question');
      calls();
      press(window, '1');
      await settle();
      assert.deepEqual(calls(), []);
    });
  }
  await t.test('kanji to read', async t => {
    const { window, calls, settle } = await openTab(t, HREF, { replies: { '/ui/api/quiz': { ...question('', { ItemKey: '水', Direction: 'read' }), view: 'kanji_quiz' }, '/ui/api/answer': graded } });
    calls();
    press(window, '1');
    await settle();
    assert.deepEqual(calls(), ['POST /answer']);
  });
});

test('a key pressed in a field or on a button is that control\'s own', async t => {
  const { app, settle } = await openTab(t, HREF, { replies: practice() });
  const inside = (found) => Object.assign(new HTMLElement(), { closest: () => found });
  app.handleKey({ key: '1', target: inside({}) });
  assert.equal(app.pending, false);
  app.handleKey({ key: '1', target: inside(null) });
  assert.equal(app.pending, true);
  await settle();
});

test('a drill the app brought explains itself in the learner\'s language', async t => {
  const app = await controller(t, () => ({ payload: {} }));
  app.config = { Drills: [{ Kind: 'capital', Title: '首都', ListenHint: '聽首都。', ListenHintEN: 'Listen.' }] };
  app.prefs = { ...app.prefs, locale: 'zh-TW' };
  assert.equal(app.appListenHint('capital'), '聽首都。');
  app.prefs = { ...app.prefs, locale: 'en' };
  assert.equal(app.appListenHint('capital'), 'Listen.');
  assert.equal(app.appListenHint('kana'), '');
});

test('a new round carries nothing over from the one before', async t => {
  const { app, server } = await openTab(t, '/ui/home', { replies: practice() });
  const ask = server.replies['/ui/api/quiz'];
  await app.startSession([{ name: 'Words', href: HREF, count: 3, correct: 0, total: 0, misses: [] }]);
  await app.go('/ui/home');
  await app.start(HREF);
  assert.equal(app.guide, undefined, 'a session that was left is over');

  server.replies['/ui/api/answer'] = failed;
  await app.answer('wrong');
  assert.equal(app.answerToRetry, 'wrong');
  await app.start(HREF);
  assert.equal(app.answerToRetry, null);
  server.replies['/ui/api/answer'] = graded;
  await app.answer('wrong');
  assert.equal(app.retryQueued, true);

  // The queue runs dry, so the missed card is all that is left of this round.
  server.replies['/ui/api/quiz'] = ({ call }) => call.includes('focus=') ? ask({ call }) : { view: 'due_unavailable', data: null };
  for (let i = 0; i < 2; i++) await app.next();
  assert.equal(app.isRetry, true);
  assert.equal(app.firstAttemptsDone, true);
  assert.equal(app.retryQueued, false);
  server.replies['/ui/api/quiz'] = ask;
  await app.start(HREF);
  assert.equal(app.firstAttemptsDone, false);
  assert.deepEqual(app.tally, { total: 0, correct: 0, streak: 0 });
});

test('a second tap on learning more today asks once', async t => {
  const more = '/ui/api/daily-plan/more';
  const slow = held({ view: 'home', data: {} });
  const { app, calls } = await openTab(t, HREF, { replies: { '/ui/api/quiz': { view: 'plan_unavailable', data: { More: 5, Paused: false } }, [more]: slow.reply } });
  calls();
  app.error = 'from before';
  const asking = app.learnMoreToday();
  assert.equal(app.pending, true);
  assert.equal(app.error, '');
  await app.learnMoreToday();
  assert.deepEqual(calls(), ['POST /daily-plan/more']);
  app.switchAccount();
  slow.release();
  await asking;
  assert.deepEqual(calls(), [], 'the drill belonged to the previous account');
});
