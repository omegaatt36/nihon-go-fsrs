import test from 'node:test';
import assert from 'node:assert/strict';
import { initTelegram, launchedByTelegram, loadTelegram, onBackground, setBackButton } from '../src/lib/telegram.ts';

function shell(t) {
  const events = new Map();
  const tg = {
    initData: 'fixture', colorScheme: 'dark', ready() {}, expand() {},
    onEvent: (event, handler) => events.set(event, handler),
    offEvent: (event, handler) => { if (events.get(event) === handler) events.delete(event); },
    isVersionAtLeast: () => true,
    BackButton: { onClick: fn => events.set('back', fn), offClick: () => events.delete('back'), show() {}, hide() {} },
  };
  globalThis.window = Object.assign(new EventTarget(), { Telegram: { WebApp: tg } });
  globalThis.document = Object.assign(new EventTarget(), { hidden: false, documentElement: { classList: { toggle: t.mock.fn() } } });
  globalThis.getComputedStyle = () => ({ getPropertyValue: name => (name === '--bg' ? (tg.colorScheme === 'dark' ? ' #111 ' : ' #eee ') : '') });
  t.after(() => { delete globalThis.window; delete globalThis.document; delete globalThis.getComputedStyle; });
  return { tg, events };
}

test('only a functioning Telegram back button replaces in-page navigation', t => {
  const { tg, events } = shell(t);
  const back = t.mock.fn();
  const ctx = initTelegram(false, back);
  assert.equal(setBackButton(ctx.tg, true), true);
  events.get('back')();
  assert.equal(back.mock.callCount(), 1);
  tg.colorScheme = 'light';
  events.get('themeChanged')();
  assert.deepEqual(document.documentElement.classList.toggle.mock.calls.map(c => c.arguments), [['dark', true], ['dark', false]]);
  ctx.dispose();
  assert.equal(events.size, 0);
  tg.BackButton.show = () => { throw new Error('unsupported'); };
  assert.equal(setBackButton(tg, true), false);
  tg.isVersionAtLeast = () => false;
  assert.equal(setBackButton(tg, true), false);
  tg.initData = '';
  assert.equal(initTelegram(false, back).tg, null);
});

test('Telegram chrome takes the page background for each colour scheme', t => {
  const { tg, events } = shell(t);
  tg.setHeaderColor = t.mock.fn();
  tg.setBackgroundColor = t.mock.fn();
  initTelegram(false, () => {});
  tg.colorScheme = 'light';
  events.get('themeChanged')();
  assert.deepEqual(tg.setHeaderColor.mock.calls.map(c => c.arguments[0]), ['#111', '#eee']);
  assert.deepEqual(tg.setBackgroundColor.mock.calls.map(c => c.arguments[0]), ['#111', '#eee']);
});

test('background signals release media and foregrounding never restarts it', t => {
  const { events } = shell(t);
  const stop = t.mock.fn();
  const dispose = onBackground(stop);
  events.get('deactivated')();
  document.hidden = true;
  document.dispatchEvent(new Event('visibilitychange'));
  document.hidden = false;
  document.dispatchEvent(new Event('visibilitychange'));
  window.dispatchEvent(new Event('pagehide'));
  assert.equal(stop.mock.callCount(), 3);
  dispose();
  assert.equal(events.size, 0);
  window.dispatchEvent(new Event('pagehide'));
  assert.equal(stop.mock.callCount(), 3);
});

function page(t, { hash = '', proxy = false, storage = new Map(), outcome = 'onload' } = {}) {
  const requested = [];
  globalThis.window = proxy ? { TelegramWebviewProxy: {} } : {};
  globalThis.location = { hash };
  globalThis.sessionStorage = { getItem: key => storage.get(key) ?? null, setItem: (key, value) => storage.set(key, value) };
  globalThis.document = {
    createElement: () => ({}),
    head: { append(script) { requested.push(script.src); queueMicrotask(() => script[outcome]()); } },
  };
  t.after(() => { delete globalThis.window; delete globalThis.location; delete globalThis.sessionStorage; delete globalThis.document; });
  return { requested, storage };
}

test('a browser never requests the Telegram script', async t => {
  const { requested } = page(t, { hash: '#section' });
  await loadTelegram();
  assert.deepEqual(requested, []);
});

test('a Mini App launch loads the script, and so does a reload that lost the hash', async t => {
  const { requested, storage } = page(t, { hash: '#tgWebAppData=x&tgWebAppVersion=8.0&tgWebAppPlatform=web' });
  await loadTelegram();
  assert.deepEqual(requested, ['https://telegram.org/js/telegram-web-app.js']);
  const reloaded = page(t, { storage });
  await loadTelegram();
  assert.equal(reloaded.requested.length, 1);
});

test('a native WebView counts as Telegram without a hash or storage', t => {
  page(t, { proxy: true });
  globalThis.sessionStorage = { getItem() { throw new Error('blocked'); }, setItem() { throw new Error('blocked'); } };
  assert.equal(launchedByTelegram(), true);
  delete globalThis.window.TelegramWebviewProxy;
  assert.equal(launchedByTelegram(), false);
});

test('an unreachable telegram.org does not keep the app from starting', async t => {
  const { requested } = page(t, { hash: '#tgWebAppPlatform=ios', outcome: 'onerror' });
  await loadTelegram();
  assert.equal(requested.length, 1);
});
