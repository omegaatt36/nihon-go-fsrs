// Loads the app controller for a test, in as much of a browser as it needs.

import { readFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { compileModule } from 'svelte/compiler';

const controllerURL = new URL('../src/lib/controller.svelte.ts', import.meta.url);
const compiled = compileModule(stripTypeScriptTypes(readFileSync(controllerURL, 'utf8')), { filename: 'controller.svelte.ts', generate: 'client' })
  .js.code.replace(/from '([^']+)'/g, (_, specifier) => {
    const url = specifier.startsWith('.') ? new URL(specifier, controllerURL).href : import.meta.resolve(specifier);
    return `from '${url}'`;
  });
let instance = 0;

/** Every call gives an app of its own, which sees globals until the test ends. */
async function loadApp(t, globals) {
  const originals = new Map();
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
  // The name keeps the whole data URL out of stack traces.
  const { app } = await import(`data:text/javascript;base64,${Buffer.from(`${compiled}\n//# sourceURL=controller-${instance++}.js`).toString('base64')}`);
  return app;
}

/** A signed-in app that has not opened a page. respond answers each request with { status, payload }, or 'hangs'. */
export async function controller(t, respond) {
  const app = await loadApp(t, {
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
  });
  app.loggedIn = true;
  app.prefs = { autoAudio: false, autoNext: false, sessionLength: 1 };
  return app;
}

const storage = (entries) => {
  const values = new Map(Object.entries(entries));
  return { getItem: (key) => values.get(key) ?? null, setItem: (key, value) => values.set(key, String(value)), removeItem: (key) => values.delete(key), values };
};

/** The address bar and history of one tab. Going back fires popstate, as in a browser. */
function tabHistory(url, popped) {
  const entries = [{ url: new URL(url, 'https://app.test'), state: null }];
  let at = 0;
  const left = [];
  const move = (by) => {
    if (!entries[at + by]) return;
    at += by;
    popped();
  };
  const entry = (state, address) => ({ url: new URL(address ?? entries[at].url, entries[at].url), state: structuredClone(state) });
  return {
    entries,
    /** Other sites the app sent the tab to. */
    left,
    get address() { return entries[at].url.pathname + entries[at].url.search; },
    location: {
      get href() { return entries[at].url.href; },
      get pathname() { return entries[at].url.pathname; },
      get search() { return entries[at].url.search; },
      get hash() { return entries[at].url.hash; },
      assign: (address) => { left.push(address); },
    },
    history: {
      scrollRestoration: 'auto',
      get state() { return entries[at].state; },
      pushState: (state, _, address) => { entries.splice(at + 1, Infinity, entry(state, address)); at++; },
      replaceState: (state, _, address) => { entries[at] = entry(state, address); },
      back: () => move(-1),
      forward: () => move(1),
    },
  };
}

/**
 * Opens the app at url in a browser tab, as a learner does, against a server
 * that knows who is signed in. By default every page answers with a view named
 * after its path. server can be changed during the test:
 *   session    whether this tab has one
 *   account    what bootstrap says about the signed-in account
 *   bootstrap  what bootstrap says to everyone
 *   replies    by path, an envelope, { status, payload } or a function of the request giving one
 */
export async function openTab(t, url, { session = true, account = {}, bootstrap = {}, replies = {}, stored = {}, confirm = true, telegram, viewport } = {}) {
  const server = { session, account: { UserID: '7', Preferences: { Prefs: { autoAudio: false, sessionLength: 10 } }, ...account }, bootstrap, replies, down: false };
  const requests = [];
  let waiting = 0;
  const answer = async (request) => {
    const { path } = request;
    let reply = server.replies[path];
    if (typeof reply === 'function') reply = await reply(request);
    if (reply) return reply.payload ? reply : { payload: reply };
    if (path === '/ui/api/bootstrap') {
      return { payload: { view: 'bootstrap', data: { DevMode: false, HasSession: server.session, ...server.bootstrap, ...(server.session ? server.account : {}) } } };
    }
    if (path === '/ui/api/auth/sign-out') {
      server.session = false;
      return { payload: {} };
    }
    if (path.startsWith('/ui/api/auth')) {
      server.session = true;
      return { payload: { authorized: true } };
    }
    if (!server.session && path !== '/ui/api/about') return { status: 401, payload: { error: 'unauthorized' } };
    return { payload: { view: path.split('/').pop(), data: {} } };
  };
  const fetch = async (address, { method = 'GET', body, headers } = {}) => {
    const path = address.split('?', 1)[0];
    const request = { path, call: `${method} ${address.replace('/ui/api', '')}`, body, headers: new Headers(headers) };
    requests.push(request);
    waiting++;
    try {
      if (server.down) throw new TypeError('Failed to fetch');
      const { status = 200, payload, roundTotal } = await answer(request);
      return new Response(JSON.stringify(payload), { status, headers: roundTotal ? { 'X-Nihongo-Round-Total': roundTotal } : {} });
    } finally {
      waiting--;
    }
  };

  const window = Object.assign(new EventTarget(), {
    scrollY: 0,
    scrollTo: (_, y) => { window.scrollY = y; },
    confirm: (message) => { asked.push(message); return tab.confirm; },
    ...(telegram && { Telegram: { WebApp: telegram } }),
    visualViewport: viewport,
  });
  const document = Object.assign(new EventTarget(), { hidden: false, documentElement: { classList: { toggle() {} } } });
  const asked = [];
  const nav = tabHistory(url, () => window.dispatchEvent(new Event('popstate')));
  const local = storage(stored);
  const audio = { src: '', pause() {}, async play() {} };
  let unmount = () => {};
  // Before loadApp puts the real globals back: closing the tab takes its listeners off, and drops a save that has not gone out.
  t.after(() => tab.close());
  const app = await loadApp(t, {
    Audio: class { constructor() { return audio; } },
    HTMLElement: class {}, HTMLInputElement: class {}, HTMLTextAreaElement: class {},
    matchMedia: () => new EventTarget(),
    getComputedStyle: () => ({ getPropertyValue: () => '' }),
    localStorage: local, sessionStorage: storage({}),
    window, document, location: nav.location, history: nav.history, fetch,
  });
  const tab = {
    app, server, window, document, audio, asked, confirm, local: local.values,
    history: nav.history, entries: nav.entries, left: nav.left,
    get address() { return nav.address; },
    requests,
    /** The requests since the last call, as 'METHOD /path?query', without the /ui/api every one starts with. */
    calls: () => requests.splice(0).map((request) => request.call),
    /** Waits until the app has nothing left to load. A page it queued starts on a timer, so it must stay idle past one. */
    async settle() {
      for (let idle = 0; idle < 3; idle = waiting > 0 || app.pending ? 0 : idle + 1) await new Promise((resolve) => setTimeout(resolve, 1));
    },
    close() {
      unmount();
      unmount = () => {};
    },
  };
  unmount = app.mount();
  await tab.settle();
  return tab;
}

/** A request held back until the test lets it go. */
export function held(reply) {
  let release;
  const gate = new Promise((resolve) => { release = resolve; });
  return { release, reply: async () => { await gate; return reply; } };
}

/** The part of Telegram's Mini App object the app uses. */
export function telegramApp({ initData = 'signed-by-telegram', language = 'en', confirm = true } = {}) {
  const tg = {
    initData, initDataUnsafe: { user: { language_code: language } }, colorScheme: 'light', confirm, asked: [], felt: [],
    ready() {}, expand() {}, isVersionAtLeast: () => true, onEvent() {}, offEvent() {},
    showConfirm(message, done) { tg.asked.push(message); done(tg.confirm); },
    HapticFeedback: { notificationOccurred: (kind) => { tg.felt.push(kind); } },
    BackButton: {
      visible: false,
      show() { this.visible = true; }, hide() { this.visible = false; },
      onClick(press) { this.press = press; }, offClick() { delete this.press; },
    },
  };
  return tg;
}
