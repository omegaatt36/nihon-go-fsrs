import { test } from 'node:test';
import assert from 'node:assert/strict';
import { rememberOAuthResume, takeOAuthResume } from '../src/lib/oauth-resume.ts';

function withSessionStorage(run) {
  const entries = new Map();
  const original = globalThis.sessionStorage;
  globalThis.sessionStorage = {
    getItem: (key) => entries.get(key) ?? null,
    setItem: (key, value) => entries.set(key, String(value)),
    removeItem: (key) => entries.delete(key),
  };
  try { run(); } finally { globalThis.sessionStorage = original; }
}

test('a consent page named by ?resume= comes back once', () => {
  withSessionStorage(() => {
    rememberOAuthResume('?resume=' + encodeURIComponent('/oauth/authorize?client_id=x&state=y'));
    assert.equal(takeOAuthResume(), '/oauth/authorize?client_id=x&state=y');
    assert.equal(takeOAuthResume(), undefined);
  });
});

test('only the consent page is remembered', () => {
  withSessionStorage(() => {
    for (const target of ['https://evil.example/', '//evil.example/oauth/authorize?', '/ui/home', '/oauth/token?x=1']) {
      rememberOAuthResume('?resume=' + encodeURIComponent(target));
      assert.equal(takeOAuthResume(), undefined, target);
    }
  });
});

test('without storage nothing is remembered', () => {
  const original = globalThis.sessionStorage;
  globalThis.sessionStorage = undefined;
  try {
    rememberOAuthResume('?resume=' + encodeURIComponent('/oauth/authorize?a=b'));
    assert.equal(takeOAuthResume(), undefined);
  } finally {
    globalThis.sessionStorage = original;
  }
});
