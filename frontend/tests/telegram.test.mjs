import test from 'node:test';
import assert from 'node:assert/strict';
import { initTelegram, onBackground, setBackButton } from '../src/lib/telegram.ts';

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
