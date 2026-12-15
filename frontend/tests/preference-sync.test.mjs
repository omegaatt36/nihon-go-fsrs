import test from 'node:test';
import assert from 'node:assert/strict';
import { PreferenceSync } from '../src/lib/preference-sync.ts';
import { defaultPrefs, defaultSettings } from '../src/lib/settings.ts';

function storage() {
  const values = new Map();
  globalThis.localStorage = { getItem: key => values.get(key) ?? null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) };
}
const value = (autoAudio = false) => ({ settings: defaultSettings, prefs: { ...defaultPrefs, autoAudio } });

test('reactive proxy settings are copied and writes carry the originating account', async () => {
  storage();
  let headers;
  const sync = new PreferenceSync(() => {}, async (_url, options) => { headers = options.headers; return { ok: true }; });
  sync.attach('9007199254740993');
  sync.save({ settings: new Proxy(defaultSettings, {}), prefs: new Proxy(defaultPrefs, {}) });
  await sync.retry();
  assert.equal(headers['X-Nihongo-Account'], '9007199254740993');
  sync.detach();
});

test('HTTP failure preserves account queue across refresh and successful retry clears it', async () => {
  storage();
  const statuses = [];
  const sync = new PreferenceSync(s => statuses.push(s), async () => ({ ok: false, status: 500 }));
  sync.attach('alice');
  sync.save(value());
  await sync.retry();
  assert.equal(statuses.at(-1), 'failed');
  sync.detach();
  const restored = new PreferenceSync(s => statuses.push(s), async () => ({ ok: true }));
  assert.deepEqual(restored.attach('alice'), value());
  await restored.retry();
  assert.equal(statuses.at(-1), 'saved');
  assert.equal(restored.attach('alice'), undefined);
  restored.detach();
});

test('switch account cancels debounce and ignores a late in-flight completion', async () => {
  storage();
  const statuses = [];
  let finish;
  let signal;
  const sync = new PreferenceSync(s => statuses.push(s), async (_url, options) => {
    signal = options.signal;
    return new Promise(resolve => { finish = resolve; });
  });
  sync.attach('alice');
  sync.save(value());
  const request = sync.retry();
  assert.equal(sync.attach('bob'), undefined);
  assert.equal(signal.aborted, true);
  finish({ ok: true });
  await request;
  assert.equal(statuses.at(-1), 'saved');
  assert.deepEqual(sync.attach('alice'), value());
  sync.detach();
});

test('changes during a request serialize and retain the newest payload', async () => {
  storage();
  const bodies = [];
  const completions = [];
  const sync = new PreferenceSync(() => {}, async (_url, options) => {
    bodies.push(JSON.parse(options.body));
    return new Promise(resolve => completions.push(resolve));
  });
  sync.attach('alice');
  sync.save(value());
  const request = sync.retry();
  sync.save(value(true));
  assert.equal(bodies.length, 1);
  completions[0]({ ok: true });
  await request;
  assert.equal(bodies.length, 2);
  assert.equal(bodies[1].prefs.autoAudio, true);
  completions[1]({ ok: true });
  await Promise.resolve();
  sync.detach();
});

test('offline rejection remains retryable without another settings edit', async () => {
  storage();
  let online = false;
  let status;
  const sync = new PreferenceSync(s => { status = s; }, async () => {
    if (!online) throw new TypeError('offline');
    return { ok: true };
  });
  sync.attach('alice');
  sync.save(value());
  await sync.retry();
  assert.equal(status, 'failed');
  online = true;
  await sync.retry();
  assert.equal(status, 'saved');
  sync.detach();
});

test('default transport calls fetch with the browser global as receiver', async t => {
  storage();
  const statuses = [];
  const request = t.mock.method(globalThis, 'fetch', async function (url) {
    if (this !== globalThis) throw new TypeError('Illegal invocation');
    return { ok: url === '/ui/api/preferences' };
  });
  const sync = new PreferenceSync(status => statuses.push(status));
  sync.attach('42');
  sync.save(value());
  await sync.retry();
  assert.equal(request.mock.callCount(), 1);
  assert.equal(statuses.at(-1), 'saved');
  assert.equal(sync.attach('42'), undefined);
  sync.detach();
});
