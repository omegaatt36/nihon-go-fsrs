import { test } from 'node:test';
import assert from 'node:assert/strict';
import { held, openTab, telegramApp } from './controller-tab.mjs';

const refused = { status: 401, payload: { authorized: false } };
const failed = { status: 500, payload: { error: 'Internal Server Error' } };
const SETTINGS = 'nihongo_settings_v2';
const PREFS = 'nihongo_prefs_v2';
const unsaved = (account) => `nihongo_pending_preferences_v1:${account}`;
const round = (account) => `nihongo_round_v1:${account}`;

const today = () => {
  const now = new Date();
  return [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((n) => String(n).padStart(2, '0')).join('-');
};
const unfinishedRound = () => JSON.stringify({
  href: '/ui/quiz?kind=kana', skipped: [], day: today(),
  session: { total: 1, correct: 1, streak: 1, answers: 1, misses: [], queue: [], retried: [] },
});

test('a learner with a session opens straight on the page in the address, with their own settings', async t => {
  const { app, calls, address, local } = await openTab(t, '/ui/stats?range=week', {
    account: {
      Preferences: { Settings: { kana: { mode: 'katakana' } }, Prefs: { sessionLength: 20, locale: 'en' } },
      Language: { Target: 'en', SpeechVoice: 'en-GB' },
    },
    stored: { [round('7')]: unfinishedRound() },
  });
  assert.deepEqual(calls(), ['GET /bootstrap', 'GET /stats?range=week']);
  assert.equal(app.loggedIn, true);
  assert.equal(app.screen.view, 'stats');
  assert.equal(address, '/ui/stats?range=week');
  assert.equal(app.settings.kana.mode, 'katakana');
  assert.equal(app.prefs.sessionLength, 20);
  assert.equal(app.locale, 'en');
  assert.equal(app.targetLang, 'en');
  assert.equal(app.speechVoice, 'en-GB');
  assert.equal(app.unfinished?.href, '/ui/quiz?kind=kana');
  assert.equal(app.preferenceStatus, 'saved');
  assert.equal(JSON.parse(local.get(SETTINGS)).kana.mode, 'katakana');
  assert.equal(JSON.parse(local.get(PREFS)).sessionLength, 20);
});

test('a visitor without a session gets the sign-in page and no page behind it is asked for', async t => {
  const { app, calls, address } = await openTab(t, '/ui/stats', { session: false });
  assert.deepEqual(calls(), ['GET /bootstrap']);
  assert.equal(app.screen.view, 'login');
  assert.equal(app.loggedIn, false);
  assert.equal(app.error, '');
  assert.equal(app.preferenceStatus, 'local');
  assert.equal(address, '/ui/stats');
});

test('the app says so when it cannot start, and starts once the server is back', async t => {
  for (const reply of [failed, { view: 'home', data: {} }]) {
    await t.test(reply === failed ? 'an error' : 'an unexpected answer', async t => {
      const { app, server, settle } = await openTab(t, '/ui/stats', { replies: { '/ui/api/bootstrap': reply } });
      assert.equal(app.screen.view, 'boot_error');
      assert.equal(app.error, app.t('error.auth.boot'));
      delete server.replies['/ui/api/bootstrap'];
      await app.boot();
      await settle();
      assert.equal(app.screen.view, 'stats');
      assert.equal(app.error, '');
    });
  }
});

const waysIn = [
  { name: 'a one-time code', signIn: (app) => app.signInWithCode('ABCD-1234'), call: 'POST /auth/otp', body: { code: 'ABCD-1234' }, failure: 'error.auth.otp' },
  { name: 'a guest', signIn: (app) => app.signInAsGuest(), call: 'POST /auth?guest=true', failure: 'error.auth.guest' },
  { name: 'the local learner', signIn: (app) => app.signInLocally(), call: 'POST /auth?local=true', failure: 'error.auth.failed' },
];

for (const { name, signIn, call, body, failure } of waysIn) {
  test(`signing in as ${name} opens home with the account's settings`, async t => {
    const tab = await openTab(t, '/ui/stats', { session: false, account: { Preferences: { Prefs: { sessionLength: 20 } } } });
    const { app, requests, calls } = tab;
    calls();
    await signIn(app);
    assert.deepEqual(body, requests[0].body && JSON.parse(requests[0].body));
    assert.equal(requests[0].headers.get('Content-Type'), body ? 'application/json' : null);
    assert.ok(requests[0].headers.get('X-Nihongo-Timezone'), 'a new account needs the learner\'s time zone');
    assert.deepEqual(calls(), [call, 'GET /bootstrap', 'GET /home']);
    assert.equal(app.loggedIn, true);
    assert.equal(app.config.UserID, '7');
    assert.equal(app.prefs.sessionLength, 20);
    assert.equal(app.screen.view, 'home');
    assert.equal(tab.address, '/ui/home');
    assert.equal(app.pending, false);
  });

  test(`a refused sign-in as ${name} says why and can be tried again`, async t => {
    const { app, server, calls } = await openTab(t, '/ui/', { session: false });
    const path = call.split(' ')[1].split('?')[0];
    const attempts = [
      [refused, failure],
      [{ payload: { authorized: false } }, failure],
      [failed, failure],
      [() => { throw new TypeError('Failed to fetch'); }, 'error.network'],
    ];
    for (const [reply, message] of attempts) {
      server.replies[`/ui/api${path}`] = reply;
      calls();
      await signIn(app);
      assert.deepEqual(calls(), [call]);
      assert.equal(app.error, app.t(message));
      assert.equal(app.screen.view, 'login');
      assert.equal(app.loggedIn, false);
      assert.equal(app.pending, false);
    }
    delete server.replies[`/ui/api${path}`];
    await signIn(app);
    assert.equal(app.screen.view, 'home');
    assert.equal(app.error, '');
  });
}

test('a second tap while signing in sends nothing more', async t => {
  const { app, server, calls } = await openTab(t, '/ui/', { session: false });
  const slow = held({ payload: { authorized: false } });
  server.replies['/ui/api/auth/otp'] = slow.reply;
  calls();
  const signingIn = app.signInWithCode('ABCD-1234');
  assert.equal(app.pending, true);
  await app.signInWithCode('ABCD-1234');
  await app.openProvider('sign-in');
  slow.release();
  await signingIn;
  assert.deepEqual(calls(), ['POST /auth/otp']);
  assert.equal(app.error, app.t('error.auth.otp'));

  const second = held({ payload: { authorized: false } });
  server.replies['/ui/api/auth/otp'] = second.reply;
  const again = app.signInWithCode('ABCD-1235');
  assert.equal(app.error, '', 'the last refusal is not about this code');
  second.release();
  await again;
});

test('a sign-in that cannot be confirmed stays on the sign-in page', async t => {
  const { app, server } = await openTab(t, '/ui/', { session: false });
  server.replies['/ui/api/bootstrap'] = failed;
  await app.signInAsGuest();
  assert.equal(app.screen.view, 'login');
  assert.equal(app.loggedIn, false);
  assert.equal(app.error, app.t('error.network'));
  assert.equal(app.pending, false);
});

test('a language picked before signing in stays unless the account has its own', async t => {
  for (const [saved, kept] of [['', 'en'], ['zh-TW', 'zh-TW']]) {
    await t.test(saved ? 'the account has one' : 'the account has none', async t => {
      const { app, server, requests } = await openTab(t, '/ui/', { session: false, account: { Preferences: { Prefs: { locale: saved } } } });
      app.setPrefs({ locale: 'en' });
      assert.equal(app.locale, 'en');
      assert.equal(app.preferenceStatus, 'local', 'nobody is signed in to save it for');
      await app.signInAsGuest();
      assert.equal(app.prefs.locale, kept);
      assert.equal(requests.at(-1).headers.get('X-Nihongo-Locale'), kept);
      assert.equal(app.preferenceStatus, saved ? 'saved' : 'saving', 'only a language the account lacks is new to it');
      app.switchAccount();
      server.account = { UserID: '8', Preferences: { Prefs: { locale: '' } } };
      await app.signInAsGuest();
      assert.equal(app.prefs.locale, '', 'the choice was not for whoever signs in next');
    });
  }
});

test('settings that never reached the server win over the older ones it has, and are sent again', async t => {
  const { app, requests } = await openTab(t, '/ui/home', {
    stored: { [unsaved('7')]: JSON.stringify({ settings: { kana: { mode: 'katakana' } }, prefs: { sessionLength: 20 } }) },
    replies: { '/ui/api/preferences': { view: 'preferences', data: {} } },
  });
  assert.equal(app.prefs.sessionLength, 20);
  const sent = requests.filter((request) => request.path === '/ui/api/preferences');
  assert.equal(sent.length, 1);
  assert.equal(JSON.parse(sent[0].body).prefs.sessionLength, 20);
  assert.equal(app.preferenceStatus, 'saved');
});

test('an account without saved settings gets the ones on this device', async t => {
  const { app } = await openTab(t, '/ui/home', { account: { Preferences: null } });
  assert.equal(app.preferenceStatus, 'saving');
});

test('a changed setting is kept on this device and sent to the account', async t => {
  const { app, local, requests } = await openTab(t, '/ui/home');
  app.setPrefs({ sessionLength: 20 });
  assert.equal(app.prefs.sessionLength, 20);
  assert.equal(JSON.parse(local.get(PREFS)).sessionLength, 20);
  app.setPrefs({ locale: 'zh-TW' });
  await app.go('/ui/stats');
  assert.equal(requests.at(-1).headers.get('X-Nihongo-Locale'), 'zh-TW');
  assert.equal(JSON.parse(local.get(unsaved('7'))).prefs.sessionLength, 20);
  app.settings.kana.mode = 'katakana';
  app.persistSettings();
  assert.equal(JSON.parse(local.get(SETTINGS)).kana.mode, 'katakana');
  assert.equal(JSON.parse(local.get(unsaved('7'))).settings.kana.mode, 'katakana');
  assert.equal(app.preferenceStatus, 'saving');
});

test('signing out ends the session and leaves nothing of the learner on screen', async t => {
  const { app, calls, asked } = await openTab(t, '/ui/devices', { stored: { [round('7')]: unfinishedRound() } });
  assert.ok(app.unfinished);
  calls();
  await app.signOut(false);
  assert.deepEqual(calls(), ['POST /auth/sign-out', 'GET /bootstrap']);
  assert.deepEqual(asked, []);
  assert.equal(app.screen.view, 'login');
  assert.equal(app.loggedIn, false);
  assert.equal(app.canResume, false, 'there is no session left to go back to');
  assert.equal(app.unfinished, undefined);
  assert.equal(app.preferenceStatus, 'local');
  assert.equal(app.error, '');
  assert.equal(app.pending, false);
});

test('a sign-out the server did not confirm keeps the learner signed in', async t => {
  const { app, server, calls } = await openTab(t, '/ui/devices');
  for (const reply of [failed, () => { throw new TypeError('Failed to fetch'); }]) {
    server.replies['/ui/api/auth/sign-out'] = reply;
    calls();
    await app.signOut(false);
    assert.deepEqual(calls(), ['POST /auth/sign-out']);
    assert.equal(app.loggedIn, true);
    assert.equal(app.screen.view, 'devices');
    assert.equal(app.error, app.t('devices.signOutFailed'));
    assert.equal(app.pending, false);
  }
});

test('a second tap while signing out sends nothing more', async t => {
  const { app, server, calls } = await openTab(t, '/ui/devices', { replies: { '/ui/api/auth/sign-out': failed } });
  await app.signOut(false);
  const slow = held({ payload: {} });
  server.replies['/ui/api/auth/sign-out'] = slow.reply;
  calls();
  const leaving = app.signOut(false);
  assert.equal(app.pending, true);
  assert.equal(app.error, '');
  await app.signOut(false);
  assert.deepEqual(calls(), ['POST /auth/sign-out']);
  slow.release();
  await leaving;
});

test('a guest is asked before signing out, because nothing brings their progress back', async t => {
  const tab = await openTab(t, '/ui/devices');
  const { app, calls, asked } = tab;
  calls();
  tab.confirm = false;
  await app.signOut(true);
  assert.deepEqual(asked, [app.t('devices.confirmGuest')]);
  assert.deepEqual(calls(), []);
  assert.equal(app.loggedIn, true);
  tab.confirm = true;
  await app.signOut(true);
  assert.equal(app.screen.view, 'login');
});

test('switching account keeps the session, so the learner can come straight back', async t => {
  const { app, calls, settle } = await openTab(t, '/ui/stats', { stored: { [round('7')]: unfinishedRound() } });
  app.switchAccount();
  assert.equal(app.screen.view, 'login');
  assert.equal(app.loggedIn, false);
  assert.equal(app.canResume, true);
  assert.equal(app.unfinished, undefined);
  assert.equal(app.preferenceStatus, 'local');
  calls();
  const resuming = app.resumeAccount();
  assert.equal(app.screen.view, 'loading');
  await resuming;
  await settle();
  assert.deepEqual(calls(), ['GET /bootstrap', 'GET /stats']);
  assert.equal(app.screen.view, 'stats');
  assert.equal(app.loggedIn, true);
});

test('signing in as someone else takes away the way back', async t => {
  const { app } = await openTab(t, '/ui/home');
  app.switchAccount();
  await app.signInAsGuest();
  assert.equal(app.canResume, false);
});

test('an answer for the previous account never shows after switching', async t => {
  const reviewed = held({ view: 'review', data: { Sections: [] } });
  const lost = held(failed);
  const { app, server } = await openTab(t, '/ui/home', { replies: { '/ui/api/review': reviewed.reply, '/ui/api/stats': lost.reply } });
  for (const [path, slow] of [['/ui/review', reviewed], ['/ui/stats', lost]]) {
    const loading = app.go(path);
    app.switchAccount();
    assert.equal(app.pending, false, 'the sign-in page must not wait for the old request');
    slow.release();
    assert.equal(await loading, false);
    assert.equal(app.screen.view, 'login');
    assert.equal(app.error, '');
    assert.equal(server.session, true);
    await app.resumeAccount();
  }
});

test('a sign-in answered after the learner went back to their account changes nothing', async t => {
  for (const [name, reply] of [['accepted', { payload: { authorized: true } }], ['refused', refused], ['lost', undefined]]) {
    await t.test(name, async t => {
      const slow = held(reply);
      const { app, calls } = await openTab(t, '/ui/home', {
        replies: { '/ui/api/auth/otp': async () => await slow.reply() ?? Promise.reject(new TypeError('Failed to fetch')) },
      });
      app.switchAccount();
      const signingIn = app.signInWithCode('ABCD-1234');
      app.switchAccount();
      calls();
      slow.release();
      await signingIn;
      assert.deepEqual(calls(), []);
      assert.equal(app.screen.view, 'login');
      assert.equal(app.error, '');
      assert.equal(app.pending, false);
    });
  }
});

test('a session that ended elsewhere leads to the sign-in page, which says so', async t => {
  const { app, server, window } = await openTab(t, '/ui/home');
  server.session = false;
  window.scrollY = 300;
  assert.equal(await app.go('/ui/stats'), false);
  assert.equal(window.scrollY, 0);
  assert.equal(app.screen.view, 'login');
  assert.equal(app.loggedIn, false);
  assert.equal(app.error, app.t('error.auth.expired'));
  assert.equal(app.preferenceStatus, 'local');
  assert.equal(await app.go('/ui/stats'), false);
  assert.equal(app.screen.view, 'login');
});

test('the outcome the outside provider left in the address is shown once', async t => {
  const cases = [
    { reason: 'cancelled', error: 'error.external.cancelled' },
    { reason: 'unlinked', error: 'error.external.unlinked' },
    { reason: 'unlinked', bootstrap: { JoinRequests: true }, error: 'error.external.unlinkedJoin' },
    { reason: 'cancelled', bootstrap: { JoinRequests: true }, error: 'error.external.cancelled' },
    { reason: 'requested', join: 'login.join.requested' },
    { reason: 'declined', join: 'login.join.declined' },
  ];
  for (const { reason, bootstrap, error, join } of cases) {
    await t.test(`${reason}${bootstrap ? ' where visitors can ask to join' : ''}`, async t => {
      const tab = await openTab(t, `/ui/?sign_in=${reason}`, { session: false, bootstrap });
      const { app } = tab;
      assert.equal(app.screen.view, 'login');
      assert.equal(app.error, error ? app.t(error) : '');
      assert.equal(app.joinOutcome, join ?? '');
      assert.equal(tab.address, '/ui/');
    });
  }
  await t.test('a learner who is signed in already', async t => {
    const { app } = await openTab(t, '/ui/devices?sign_in=cancelled');
    assert.equal(app.screen.view, 'devices');
    assert.equal(app.error, '');
  });
});

test('the outside provider is told why the learner comes, and gets the tab', async t => {
  const { app, requests, calls, left } = await openTab(t, '/ui/', { session: false, replies: { '/ui/api/auth/oidc': { payload: { url: 'https://id.example/authorize' } } } });
  for (const [purpose, sent] of [['sign-in', { link: false, join: false }], ['join', { link: false, join: true }], ['link', { link: true, join: false }]]) {
    calls();
    const leaving = app.openProvider(purpose);
    assert.equal(app.pending, true);
    await leaving;
    assert.deepEqual(JSON.parse(requests[0].body), sent);
    assert.deepEqual(left.splice(0), ['https://id.example/authorize']);
    assert.equal(app.error, '');
    assert.equal(app.pending, false);
  }
});

test('an outside provider that cannot be reached leaves the learner on the page with the reason', async t => {
  const { app, left } = await openTab(t, '/ui/', { session: false, replies: { '/ui/api/auth/oidc': { status: 502, payload: { url: 'https://id.example/authorize' } } } });
  await app.openProvider('sign-in');
  assert.deepEqual(left, []);
  assert.equal(app.error, app.t('error.external.failed'));
  assert.equal(app.pending, false);
});

test('a learner an AI app sent here goes back to its consent page once signed in', async t => {
  const consent = '/oauth/authorize?client_id=reader';
  const entry = `/ui/?resume=${encodeURIComponent(consent)}`;
  await t.test('signed in already', async t => {
    const { left, calls } = await openTab(t, entry);
    assert.deepEqual(left, [consent]);
    assert.deepEqual(calls(), ['GET /bootstrap']);
  });
  await t.test('after signing in', async t => {
    const { app, left, calls } = await openTab(t, entry, { session: false });
    assert.deepEqual(left, []);
    calls();
    await app.signInAsGuest();
    assert.deepEqual(left, [consent]);
    assert.deepEqual(calls(), ['POST /auth?guest=true', 'GET /bootstrap'], 'home would flash by');
  });
});

test('inside Telegram the app signs in by itself', async t => {
  const { app, requests, calls } = await openTab(t, '/ui/', { session: false, telegram: telegramApp({ language: 'zh-hant' }) });
  assert.equal(requests[1].headers.get('X-Telegram-Init-Data'), 'signed-by-telegram');
  assert.equal(requests[2].headers.get('X-Nihongo-Locale'), 'zh-TW');
  assert.deepEqual(calls(), ['GET /bootstrap', 'POST /auth', 'GET /bootstrap', 'GET /home']);
  assert.equal(app.inTelegram, true);
  assert.equal(app.locale, 'zh-TW');
});

test('About opens inside Telegram without signing in', async t => {
  const { app, calls } = await openTab(t, '/ui/about', { session: false, telegram: telegramApp() });
  assert.deepEqual(calls(), ['GET /bootstrap', 'GET /about']);
  assert.equal(app.screen.view, 'about');
  assert.equal(app.loggedIn, false);
});
