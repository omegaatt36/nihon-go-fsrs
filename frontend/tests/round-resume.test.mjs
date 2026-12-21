import { test } from 'node:test';
import assert from 'node:assert/strict';
import { clearRound, loadRound, localDay, saveRound } from '../src/lib/round-resume.ts';

function memoryStorage() {
  const entries = new Map();
  return {
    entries,
    getItem: (key) => entries.get(key) ?? null,
    setItem: (key, value) => entries.set(key, String(value)),
    removeItem: (key) => entries.delete(key),
  };
}

function withStorage(storage, run) {
  const original = globalThis.localStorage;
  globalThis.localStorage = storage;
  try { run(); } finally { globalThis.localStorage = original; }
}

const round = (overrides = {}) => ({
  href: '/ui/quiz?kind=vocab&set=n5',
  limit: 5,
  session: { total: 3, correct: 2, streak: 1, answers: 3, misses: [{ kind: 'vocab', key: '食べる', direction: 'forward' }], queue: [], retried: [] },
  skipped: [],
  day: '2026-12-17',
  ...overrides,
});

test('a saved round comes back for the same account on the same day', () => {
  withStorage(memoryStorage(), () => {
    saveRound('42', round({ started: '2026-12-17T01:00:00.000Z' }));
    assert.deepEqual(loadRound('42', '2026-12-17'), round({ started: '2026-12-17T01:00:00.000Z' }));
    assert.equal(loadRound('7', '2026-12-17'), undefined);
    clearRound('42');
    assert.equal(loadRound('42', '2026-12-17'), undefined);
  });
});

test('a round from an earlier day, an empty round or a damaged entry is not offered', () => {
  const storage = memoryStorage();
  withStorage(storage, () => {
    saveRound('42', round());
    assert.equal(loadRound('42', '2026-12-18'), undefined);
    saveRound('42', round({ session: { ...round().session, total: 0, correct: 0 } }));
    assert.equal(loadRound('42', '2026-12-17'), undefined);
    saveRound('42', round({ href: 'https://example.com/ui/quiz' }));
    assert.equal(loadRound('42', '2026-12-17'), undefined);
    saveRound('42', round({ session: { ...round().session, correct: 9 } }));
    assert.equal(loadRound('42', '2026-12-17'), undefined);
    saveRound('42', round({ started: 1797580000 }));
    assert.equal(loadRound('42', '2026-12-17'), undefined);
    storage.entries.set('nihongo_round_v1:42', '{not json');
    assert.equal(loadRound('42', '2026-12-17'), undefined);
  });
});

test('the day is the learner’s local calendar day', () => {
  assert.equal(localDay(new Date(2026, 0, 5, 23, 30)), '2026-01-05');
});

test('a short session between steps comes back before its next answer', () => {
  const step = { name: 'Words', href: '/ui/quiz?kind=vocab', count: 5, correct: 4, total: 5, misses: [] };
  const empty = { total: 0, correct: 0, streak: 0, answers: 0, misses: [], queue: [], retried: [] };
  withStorage(memoryStorage(), () => {
    const between = round({ session: empty, guide: { steps: [step, { ...step, name: 'Grammar', correct: 0, total: 0 }], index: 1 } });
    saveRound('42', between);
    assert.deepEqual(loadRound('42', '2026-12-17'), between);
    saveRound('42', round({ session: empty, guide: { steps: [step], index: 0 } }));
    assert.equal(loadRound('42', '2026-12-17'), undefined);
    saveRound('42', round({ guide: { steps: [], index: 0 } }));
    assert.equal(loadRound('42', '2026-12-17'), undefined);
  });
});
