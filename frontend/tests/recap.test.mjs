import { test } from 'node:test';
import assert from 'node:assert/strict';
import { closeRecap, closedRecap } from '../src/lib/recap.ts';

test('a closed recap stays closed for its account until another week', () => {
  const entries = new Map();
  const original = globalThis.localStorage;
  globalThis.localStorage = { getItem: (k) => entries.get(k) ?? null, setItem: (k, v) => entries.set(k, String(v)), removeItem: (k) => entries.delete(k) };
  try {
    assert.equal(closedRecap('42'), '');
    closeRecap('42', '2026-03-02');
    assert.equal(closedRecap('42'), '2026-03-02');
    assert.equal(closedRecap('7'), '');
  } finally {
    globalThis.localStorage = original;
  }
});

test('a browser without storage shows the recap and does not fail', () => {
  const original = globalThis.localStorage;
  globalThis.localStorage = { getItem: () => { throw new Error('blocked'); }, setItem: () => { throw new Error('blocked'); } };
  try {
    closeRecap('42', '2026-03-02');
    assert.equal(closedRecap('42'), '');
  } finally {
    globalThis.localStorage = original;
  }
});
