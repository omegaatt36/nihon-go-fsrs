import { test } from 'node:test';
import assert from 'node:assert/strict';
import { held, openTab, telegramApp } from './controller-tab.mjs';

const kana = { Mode: 'hiragana', Direction: 'forward', Hiragana: 'あ', Prompt: 'a', Answer: 'あ', Options: ['あ', 'い'], NextHref: '/ui/quiz?kind=kana' };
const quiz = { view: 'quiz', data: kana };
const article = { view: 'reading', data: { Feed: { Source: { ID: 'own' } }, Article: { ID: 'own-3' } } };
const failed = { status: 500, payload: { error: 'Internal Server Error' } };
const urls = (entries) => entries.map(({ url }) => url.pathname + url.search);

test('opening a page adds it to the history once, from the top', async t => {
  const { app, window, entries, settle, history } = await openTab(t, '/ui/home');
  window.scrollY = 300;
  assert.equal(await app.go('/ui/stats'), true);
  assert.deepEqual(urls(entries), ['/ui/home', '/ui/stats']);
  assert.equal(window.scrollY, 0);
  window.scrollY = 40;
  await app.go('/ui/stats');
  assert.deepEqual(urls(entries), ['/ui/home', '/ui/stats'], 'reloading a page is no new step');
  assert.equal(window.scrollY, 0);

  history.back();
  await settle();
  assert.equal(app.screen.view, 'home');
  assert.equal(window.scrollY, 300, 'going back returns to where the learner was');
});

test('a page that fails to load leaves the one on screen, the address and the scroll', async t => {
  const tab = await openTab(t, '/ui/home', { replies: { '/ui/api/stats': failed } });
  const { app, window, entries } = tab;
  window.scrollY = 300;
  assert.equal(await app.go('/ui/stats'), false);
  assert.equal(app.screen.view, 'home');
  assert.equal(app.error, app.t('error.server'));
  assert.deepEqual(urls(entries), ['/ui/home']);
  assert.equal(window.scrollY, 300);
  assert.equal(app.pending, false);
  await app.go('/ui/devices');
  assert.equal(app.error, '', 'the next page starts clean');
});

test('a second tap while a page loads asks for nothing', async t => {
  const slow = held({ view: 'stats', data: {} });
  const { app, calls } = await openTab(t, '/ui/home', { replies: { '/ui/api/stats': slow.reply } });
  calls();
  const loading = app.go('/ui/stats');
  assert.equal(app.pending, true);
  assert.equal(await app.go('/ui/devices'), false);
  slow.release();
  assert.equal(await loading, true);
  assert.deepEqual(calls(), ['GET /stats']);
});

test('pressing the browser\'s back button faster than pages load ends on the page in the address', async t => {
  const tab = await openTab(t, '/ui/home');
  const { app, server, history, calls, settle } = tab;
  await app.go('/ui/stats');
  await app.go('/ui/devices');
  const slow = held({ view: 'stats', data: {} });
  server.replies['/ui/api/stats'] = slow.reply;
  calls();
  history.back();
  history.back();
  assert.deepEqual(calls(), ['GET /stats']);
  slow.release();
  await settle();
  assert.deepEqual(calls(), ['GET /home']);
  assert.equal(tab.address, '/ui/home');
  assert.equal(app.screen.view, 'home');
  await app.go('/ui/devices');
  await settle();
  assert.deepEqual(calls(), ['GET /devices'], 'the queued step is taken once');
});

test('the bare address opens home', async t => {
  for (const address of ['/ui', '/ui/']) {
    await t.test(address, async t => {
      const { app, calls } = await openTab(t, address);
      assert.deepEqual(calls(), ['GET /bootstrap', 'GET /home']);
      assert.equal(app.screen.view, 'home');
    });
  }
});

test('leaving a practice round takes its question out of the history', async t => {
  const { app, entries } = await openTab(t, '/ui/home', { replies: { '/ui/api/quiz': quiz } });
  await app.start('/ui/quiz?kind=kana');
  assert.deepEqual(urls(entries), ['/ui/home', '/ui/quiz?kind=kana']);
  await app.go('/ui/stats');
  assert.deepEqual(urls(entries), ['/ui/home', '/ui/stats']);
});

test('back goes one level up from every page', async t => {
  const cases = [
    { from: '/ui/stats', to: 'GET /home' },
    { from: '/ui/reading?source=own&id=own-3', to: 'GET /reading?source=own' },
    { from: '/ui/reading?source=own', to: 'GET /home' },
    { from: '/ui/quiz?kind=kana', to: 'GET /home' },
    { from: '/ui/browse/item?key=x', to: 'GET /browse' },
    { from: '/ui/about', to: 'GET /home' },
  ];
  for (const { from, to } of cases) {
    await t.test(from, async t => {
      const { app, calls } = await openTab(t, from, {
        replies: {
          '/ui/api/quiz': quiz,
          '/ui/api/browse/item': { view: 'browse_item', data: {} },
          '/ui/api/reading': ({ call }) => call.includes('id=') ? article : { view: 'reading', data: { ...article.data, Article: null } },
        },
      });
      calls();
      await app.back();
      assert.deepEqual(calls(), [to]);
    });
  }
});

test('back from a round with answers shows its summary', async t => {
  const { app, calls, entries } = await openTab(t, '/ui/quiz?kind=kana', {
    replies: { '/ui/api/quiz': quiz, '/ui/api/answer': { view: 'result', data: { Correct: true, NextHref: kana.NextHref } } },
  });
  await app.answer('あ');
  calls();
  await app.back();
  assert.deepEqual(calls(), ['POST /summary']);
  assert.equal(app.screen.view, 'summary');
  assert.deepEqual(urls(entries), ['/ui/home'], 'reloading the summary cannot ask the round again');
});

test('a word opened from the list or from a text goes back to the same place in it', async t => {
  for (const { from, reply } of [{ from: '/ui/browse?set=n5&page=2', reply: { view: 'browse', data: {} } }, { from: '/ui/reading?source=own&id=own-3', reply: article }]) {
    await t.test(from, async t => {
      const tab = await openTab(t, from, {
        replies: { '/ui/api/browse': reply, '/ui/api/reading': reply, '/ui/api/browse/item': { view: 'browse_item', data: {} } },
      });
      const { app, window, settle } = tab;
      window.scrollY = 480;
      await app.go('/ui/browse/item?key=a');
      assert.equal(app.detailReturn, from);
      assert.equal(window.scrollY, 0);
      // One word leads to another, and back still leads to the list.
      await app.request('/ui/browse/item?key=b', undefined, 'replace');
      assert.equal(app.detailReturn, from);
      await app.back();
      await settle();
      assert.equal(tab.address, from);
      assert.equal(app.screen.view, reply.view);
      assert.equal(app.detailReturn, '');
      assert.equal(window.scrollY, 480);
    });
  }
});

test('a word opened by its address goes back to the word list', async t => {
  const tab = await openTab(t, '/ui/browse/item?key=a', { replies: { '/ui/api/browse/item': { view: 'browse_item', data: {} } } });
  assert.equal(tab.app.detailReturn, '');
  await tab.app.back();
  assert.deepEqual(urls(tab.entries), ['/ui/browse']);
});

test('the list of texts is no place for a word to go back to', async t => {
  const { app } = await openTab(t, '/ui/reading?source=own', {
    replies: { '/ui/api/reading': { view: 'reading', data: { ...article.data, Article: null } }, '/ui/api/browse/item': { view: 'browse_item', data: {} } },
  });
  await app.go('/ui/browse/item?key=a');
  assert.equal(app.detailReturn, '');
});

test('About goes back to the sign-in page it was opened from', async t => {
  const tab = await openTab(t, '/ui/stats', { session: false });
  const { app, entries, settle } = tab;
  await app.go('/ui/about');
  assert.equal(app.screen.view, 'about');
  await app.back();
  await settle();
  assert.equal(app.screen.view, 'login');
  assert.equal(tab.address, '/ui/stats', 'the page the visitor came for is still in the address');
  assert.deepEqual(urls(entries), ['/ui/stats', '/ui/about']);
});

test('About opened by its address goes back to a clean sign-in page', async t => {
  const { app, server, entries } = await openTab(t, '/ui/about', { session: false });
  server.replies['/ui/api/about'] = failed;
  await app.go('/ui/about');
  assert.equal(app.error, app.t('error.server'));
  assert.equal(app.screen.view, 'about');
  await app.back();
  assert.equal(app.screen.view, 'login');
  assert.equal(app.error, '');
  assert.deepEqual(urls(entries), ['/ui/']);
});

test('marking a word keeps the learner\'s place, and any other change starts at the top', async t => {
  const { app, window } = await openTab(t, '/ui/browse/item?key=a', {
    replies: {
      '/ui/api/browse/item': { view: 'browse_item', data: {} },
      '/ui/api/browse/item/mark': { view: 'browse_item', data: { Mark: 'known' } },
      '/ui/api/admin/access': { view: 'admin', data: {} },
      '/ui/api/devices': { view: 'devices', data: {} },
    },
  });
  window.scrollY = 200;
  await app.mark({ Word: { Kanji: '水', Kana: 'みず' } }, 'known');
  assert.equal(window.scrollY, 200);
  await app.go('/ui/admin');
  assert.equal(window.scrollY, 0);
  window.scrollY = 200;
  await app.changeAccess('approve', '3');
  assert.equal(window.scrollY, 200);
  await app.go('/ui/devices');
  window.scrollY = 200;
  await app.signOutOthers();
  assert.equal(window.scrollY, 0);
});

test('Telegram\'s own back button shows on every page but home and the sign-in page', async t => {
  const tg = telegramApp();
  const { app, server, calls, settle } = await openTab(t, '/ui/home', {
    telegram: tg,
    replies: { '/ui/api/role-play': { status: 403, payload: { error: 'Role-play requires Gemini.', user_facing: true } } },
  });
  assert.equal(tg.BackButton.visible, false);
  await app.go('/ui/stats');
  assert.equal(tg.BackButton.visible, true);
  assert.equal(app.nativeBack, true);
  calls();
  tg.BackButton.press();
  await settle();
  assert.deepEqual(calls(), ['GET /home']);
  assert.equal(tg.BackButton.visible, false);
  assert.equal(app.nativeBack, false);
  await app.go('/ui/role-play');
  assert.equal(app.screen.view, 'restricted');
  assert.equal(tg.BackButton.visible, true);
  server.session = false;
  await app.go('/ui/stats');
  assert.equal(app.screen.view, 'login');
  assert.equal(tg.BackButton.visible, false);
});

test('an unfinished mock exam is left only when the learner says so', async t => {
  const tab = await openTab(t, '/ui/home');
  const { app, history, asked, calls, settle } = tab;
  await app.go('/ui/mock?set=n5');
  app.guardMockExit();
  calls();

  tab.confirm = false;
  await app.back();
  history.back();
  await settle();
  assert.deepEqual(asked, Array(2).fill(app.t('mock.confirmExit')));
  assert.deepEqual(calls(), []);
  assert.equal(app.screen.view, 'mock');
  assert.equal(tab.address, '/ui/mock?set=n5', 'the browser already moved, so the exam takes its address back');

  tab.confirm = true;
  history.back();
  await settle();
  assert.deepEqual(calls(), ['GET /home']);
  assert.equal(app.screen.view, 'home');
});

test('a mock exam is handed in with every answer in the order of its questions', async t => {
  const { app, requests, calls, asked } = await openTab(t, '/ui/mock?set=n5', { replies: { '/ui/api/mock': { view: 'mock_result', data: {} } } });
  calls();
  await app.submitMock('exam-1', ['b', 'a', 'd'], 61.6);
  const { path, body } = requests[0];
  assert.equal(path, '/ui/api/mock');
  assert.deepEqual([...body], [['token', 'exam-1'], ['seconds', '62'], ['choice', 'b'], ['choice', 'a'], ['choice', 'd']]);
  assert.deepEqual(asked, []);
  assert.equal(app.screen.view, 'mock_result');
});

test('a mock exam with blanks is handed in only after asking, and the blanks keep their places', async t => {
  const tab = await openTab(t, '/ui/mock?set=n5', { replies: { '/ui/api/mock': { view: 'mock_result', data: {} } } });
  const { app, requests, calls, asked } = tab;
  calls();
  tab.confirm = false;
  await app.submitMock('exam-1', ['', 'a', ''], 60);
  assert.deepEqual(asked, [app.t('mock.confirmUnanswered', { count: 2 })]);
  assert.deepEqual(calls(), []);
  tab.confirm = true;
  await app.submitMock('exam-1', ['', 'a', ''], 60);
  assert.deepEqual(requests[0].body.getAll('choice'), ['', 'a', '']);
});

test('a mock exam that could not be handed in stays open', async t => {
  const { app, server } = await openTab(t, '/ui/mock?set=n5');
  server.replies['/ui/api/mock'] = failed;
  const exam = app.screen;
  await app.submitMock('exam-1', ['a'], 60);
  assert.equal(app.screen, exam);
  assert.equal(app.error, app.t('error.server'));
});

const water = { Word: { Kanji: '水', Kana: 'みず' } };
const askFirst = [
  { name: 'deleting a textbook', run: (app) => app.deleteCourse(3, 'Trains'), asks: ['confirm.deleteCourse', { title: 'Trains' }], call: 'POST /course/delete', body: { id: '3' } },
  { name: 'erasing a drill\'s progress', run: (app) => app.resetProgress('kana'), asks: ['confirm.resetProgress', { title: 'kana' }], call: 'POST /progress/reset', body: { kind: 'kana' } },
  { name: 'marking a word forgotten', run: (app) => app.mark(water, 'forgotten'), asks: ['confirm.markForgotten'], call: 'POST /browse/item/mark', body: { key: '水\tみず', mark: 'forgotten' } },
  { name: 'signing the other devices out', run: (app) => app.signOutOthers(), asks: ['devices.confirmOthers'], call: 'POST /devices', body: { action: 'revoke_others' } },
];

for (const { name, run, asks: [key, params], call, body } of askFirst) {
  test(`${name} waits for the learner's yes`, async t => {
    const tab = await openTab(t, '/ui/home');
    const { app, requests, calls, asked } = tab;
    calls();
    tab.confirm = false;
    await run(app);
    assert.deepEqual(calls(), []);
    tab.confirm = true;
    await run(app);
    const question = app.t(key, params?.title === 'kana' ? { title: app.kindTitle('kana') } : params);
    assert.deepEqual(asked, [question, question]);
    assert.deepEqual(Object.fromEntries(requests[0].body), body);
    assert.deepEqual(calls(), [call]);
  });
}

test('marking a word known needs no question', async t => {
  const { app, asked, calls } = await openTab(t, '/ui/home');
  calls();
  await app.mark(water, 'known');
  assert.deepEqual(asked, []);
  assert.deepEqual(calls(), ['POST /browse/item/mark']);
});

test('an admin\'s decision names the request or the account it is about', async t => {
  const tab = await openTab(t, '/ui/admin');
  const { app, requests, calls, asked } = tab;
  for (const [action, field] of [['approve', 'id'], ['decline', 'id'], ['suspend', 'user_id'], ['restore', 'user_id']]) {
    calls();
    await app.changeAccess(action, '3');
    assert.deepEqual(Object.fromEntries(requests[0].body), { action, [field]: '3' });
  }
  assert.deepEqual(asked, []);
  calls();
  tab.confirm = false;
  await app.changeAccess('suspend', '3', 'Suspend them?');
  assert.deepEqual(asked, ['Suspend them?']);
  assert.deepEqual(calls(), []);
});

test('inside Telegram questions are asked in its own dialog', async t => {
  const tg = telegramApp({ confirm: false });
  const { app, calls, asked } = await openTab(t, '/ui/devices', { telegram: tg });
  calls();
  await app.signOutOthers();
  assert.deepEqual(tg.asked, [app.t('devices.confirmOthers')]);
  assert.deepEqual(asked, []);
  assert.deepEqual(calls(), []);
});

test('a form opens its page or posts its fields without reloading the app', async t => {
  const tab = await openTab(t, '/ui/home');
  const { app, requests, calls } = tab;
  const original = Object.getOwnPropertyDescriptor(globalThis, 'FormData');
  t.after(() => Object.defineProperty(globalThis, 'FormData', original));
  globalThis.FormData = class { constructor(form) { return Object.entries(form); } };
  let reloads = 2;
  const event = { preventDefault() { reloads--; }, currentTarget: { q: '水' } };
  calls();
  await app.submitForm(event, '/ui/browse', 'GET');
  assert.equal(tab.address, `/ui/browse?${new URLSearchParams({ q: '水' })}`);
  calls();
  await app.submitForm(event, '/ui/reminder');
  assert.equal(requests[0].call, 'POST /reminder');
  assert.equal(requests[0].body.get('q'), '水');
  assert.equal(reloads, 0);
});

test('an AI text is written, then opened; a failed one says why', async t => {
  const story = '/ui/api/reading/own/story';
  const { app, server, calls, asked } = await openTab(t, '/ui/reading?source=own', {
    replies: { [story]: { status: 503, payload: { error: 'AI 暫時無法回答，請稍後重試。' } }, '/ui/api/reading': article },
  });
  calls();
  await app.writeStory();
  assert.deepEqual(calls(), ['POST /reading/own/story']);
  assert.equal(app.error, 'AI 暫時無法回答，請稍後重試。');
  assert.equal(app.pending, false);

  server.replies[story] = { view: 'home', data: { ID: 'own-3' } };
  await app.writeStory();
  assert.deepEqual(calls(), ['POST /reading/own/story'], 'an answer that is no saved text opens nothing');

  const slow = held({ view: 'own_text', data: { ID: 'own-3' } });
  server.replies[story] = slow.reply;
  const writing = app.writeStory();
  assert.equal(app.error, '');
  assert.equal(app.pending, true, 'the buttons wait while the AI writes');
  await app.writeStory();
  slow.release();
  await writing;
  assert.deepEqual(calls(), ['POST /reading/own/story', 'GET /reading?source=own&id=own-3']);
  assert.equal(app.screen.data.Article.ID, 'own-3');
  assert.deepEqual(asked, []);
});

test('an AI text that arrives after switching account opens nothing', async t => {
  const slow = held({ view: 'own_text', data: { ID: 'own-3' } });
  const { app, calls } = await openTab(t, '/ui/reading?source=own', { replies: { '/ui/api/reading/own/story': slow.reply, '/ui/api/reading': article } });
  const writing = app.writeStory();
  app.switchAccount();
  calls();
  slow.release();
  await writing;
  assert.deepEqual(calls(), []);
  assert.equal(app.screen.view, 'login');
});

test('a deleted text leads back to the list, which takes its place in the history', async t => {
  const tab = await openTab(t, '/ui/reading?source=own&id=own-3', { replies: { '/ui/api/reading': article, '/ui/api/reading/own/delete': failed } });
  const { app, server, requests, calls, asked, entries } = tab;
  calls();
  tab.confirm = false;
  await app.deleteText('own-3', '朝の駅');
  assert.deepEqual(asked, [app.t('confirm.deleteText', { title: '朝の駅' })]);
  assert.deepEqual(calls(), []);

  tab.confirm = true;
  await app.deleteText('own-3', '朝の駅');
  assert.deepEqual(calls(), ['POST /reading/own/delete'], 'a text that is still there stays on screen');
  assert.equal(app.error, app.t('error.server'));

  server.replies['/ui/api/reading/own/delete'] = { view: 'own_text', data: { ID: '' } };
  await app.deleteText('own-3', '朝の駅');
  assert.equal(requests[0].body.get('id'), 'own-3');
  assert.deepEqual(calls(), ['POST /reading/own/delete', 'GET /reading?source=own']);
  assert.deepEqual(urls(entries), ['/ui/reading?source=own']);
});

test('ending a card\'s rest names the card', async t => {
  const { app, requests, calls } = await openTab(t, '/ui/review', { replies: { '/ui/api/review/rest/end': { view: 'review', data: { Sections: [] } } } });
  calls();
  assert.equal(await app.endRest({ Kind: 'vocab', Direction: 'ja_zh', Key: '水\tみず' }), true);
  assert.equal(requests[0].path, '/ui/api/review/rest/end');
  assert.deepEqual(Object.fromEntries(requests[0].body), { kind: 'vocab', direction: 'ja_zh', key: '水\tみず' });
  assert.deepEqual(app.screen, { view: 'review', data: { Sections: [] } });
});

/** A browser that can show notifications, once the learner answers permission. */
function notifications(t, { permission = 'granted', fails = false } = {}) {
  const log = [];
  const subscription = {
    async unsubscribe() { log.push('unsubscribe'); },
    toJSON: () => ({ endpoint: 'https://push.example/1', keys: { p256dh: 'p', auth: 'a' } }),
  };
  const registration = {
    pushManager: {
      getSubscription: async () => null,
      async subscribe({ applicationServerKey }) {
        if (fails) throw new Error('push service unreachable');
        log.push(`subscribe ${applicationServerKey}`);
        return subscription;
      },
    },
  };
  const fakes = {
    Notification: { requestPermission: async () => permission },
    navigator: { serviceWorker: { ready: Promise.resolve(registration), getRegistration: async () => registration } },
  };
  for (const [key, value] of Object.entries(fakes)) {
    const original = Object.getOwnPropertyDescriptor(globalThis, key);
    Object.defineProperty(globalThis, key, { configurable: true, value });
    t.after(() => { if (original) Object.defineProperty(globalThis, key, original); else delete globalThis[key]; });
  }
  registration.pushManager.getSubscription = async () => log.includes('subscribe key') ? subscription : null;
  return log;
}

test('notifications are turned on for this device, tested and turned off', async t => {
  const { app, requests, calls } = await openTab(t, '/ui/reminder');
  const log = notifications(t);
  calls();
  await app.turnOnPush('key');
  await app.testPush();
  await app.turnOffPush();
  assert.deepEqual(log, ['subscribe key', 'unsubscribe']);
  assert.deepEqual(requests.map(({ call, body }) => [call, Object.fromEntries(body)]), [
    ['POST /reminder/push', { action: 'subscribe', endpoint: 'https://push.example/1', p256dh: 'p', auth: 'a' }],
    ['POST /reminder/push', { action: 'test' }],
    ['POST /reminder/push', { action: 'unsubscribe' }],
  ]);
  assert.equal(app.error, '');
  assert.equal(app.pending, false);
});

test('notifications the learner or the browser refuses say so and tell the server nothing', async t => {
  for (const [refusal, message] of [[{ permission: 'denied' }, 'reminder.push.denied'], [{ fails: true }, 'reminder.push.failed']]) {
    await t.test(message, async t => {
      const { app, calls } = await openTab(t, '/ui/reminder');
      notifications(t, refusal);
      calls();
      app.error = 'from before';
      const asking = app.turnOnPush('key');
      assert.equal(app.pending, true, 'the button waits for the browser\'s own question');
      assert.equal(app.error, '');
      await asking;
      assert.equal(app.error, app.t(message));
      assert.deepEqual(calls(), []);
      assert.equal(app.pending, false);
    });
  }
});

test('closing the app stops it listening to the browser', async t => {
  const { app, window, calls, close, history } = await openTab(t, '/ui/quiz?kind=kana', { replies: { '/ui/api/quiz': quiz } });
  assert.equal(history.scrollRestoration, 'manual');
  app.play('a.mp3');
  app.setPrefs({ sessionLength: 20 });
  calls();
  close();
  assert.equal(history.scrollRestoration, 'auto');
  assert.equal(app.preferenceStatus, 'local');
  assert.equal(app.audioState.status, 'idle');
  for (const name of ['popstate', 'online', 'pointerdown']) window.dispatchEvent(new Event(name));
  window.dispatchEvent(Object.assign(new Event('keydown'), { key: '1' }));
  await new Promise((resolve) => setTimeout(resolve, 5));
  assert.deepEqual(calls(), []);
});

test('coming back online sends the settings that failed', async t => {
  const saved = '/ui/api/preferences';
  const { app, server, window, calls, settle } = await openTab(t, '/ui/home', {
    replies: { [saved]: failed },
    stored: { 'nihongo_pending_preferences_v1:7': JSON.stringify({ settings: {}, prefs: { sessionLength: 20 } }) },
  });
  assert.equal(app.preferenceStatus, 'failed');
  server.replies[saved] = { view: 'preferences', data: {} };
  calls();
  window.dispatchEvent(new Event('online'));
  await settle();
  assert.deepEqual(calls(), ['POST /preferences']);
  assert.equal(app.preferenceStatus, 'saved');
});

test('the weekly recap stays closed until the next week', async t => {
  const { app, local } = await openTab(t, '/ui/home');
  assert.equal(app.recapClosed('2026-W50'), false);
  app.closeRecap('2026-W50');
  assert.equal(app.recapClosed('2026-W50'), true);
  assert.equal(app.recapClosed('2026-W51'), false);
  assert.equal(local.get('nihongo_recap_v1:7'), '2026-W50');
  local.clear();
  assert.equal(app.recapClosed('2026-W50'), true, 'a browser that keeps nothing still hides it for this visit');
  local.set('nihongo_recap_v1:7', '2026-W49');
  assert.equal(app.recapClosed('2026-W49'), true);
});

test('a field the on-screen keyboard covers is scrolled into view', async t => {
  const viewport = Object.assign(new EventTarget(), { scale: 1, offsetTop: 100, height: 300 });
  const { document } = await openTab(t, '/ui/home', { viewport });
  const shown = [];
  const at = (top, bottom, Field = HTMLInputElement) => {
    document.activeElement = Object.assign(new Field(), { getBoundingClientRect: () => ({ top, bottom }), scrollIntoView: () => shown.push([top, bottom]) });
    viewport.dispatchEvent(new Event('resize'));
    return shown.splice(0).length;
  };
  assert.equal(at(350, 401), 1, 'below what is left of the screen');
  assert.equal(at(350, 401, HTMLTextAreaElement), 1);
  assert.equal(at(99, 140), 1, 'above it');
  assert.equal(at(100, 400), 0, 'in view already');
  assert.equal(at(350, 401, HTMLElement), 0, 'a button takes no keyboard');
  viewport.scale = 2;
  assert.equal(at(350, 401), 0, 'the learner zoomed in, and moves the page themselves');
});
