import { test } from 'node:test';
import assert from 'node:assert/strict';
import { loadReadingProgress, saveReadingProgress } from '../src/lib/reading-progress.ts';

test('reading progress stays separate for each account, source and article', () => {
  const values = new Map();
  const storage = { getItem: k => values.get(k) ?? null, setItem: (k, v) => values.set(k, v) };
  const saved = { sentence: 7, completed: true, ruby: false };
  assert.equal(saveReadingProgress(storage, 'alice', 'n5', 'a', saved), true);
  assert.deepEqual(loadReadingProgress(storage, 'alice', 'n5', 'a', 20), saved);
  for (const [account, source, id] of [['bob', 'n5', 'a'], ['alice', 'globalvoices', 'a'], ['alice', 'n5', 'b'], ['', 'n5', 'a']]) {
    assert.deepEqual(loadReadingProgress(storage, account, source, id, 20), { sentence: 0, completed: false, ruby: true });
  }
  assert.equal(loadReadingProgress(storage, 'alice', 'n5', 'a', 3).sentence, 2);
});

test('malformed progress and unavailable storage do not prevent reading', () => {
  for (const value of ['{', 'null', '[]', '{"sentence":-4,"completed":"yes"}', '{"sentence":1.5}']) {
    const progress = loadReadingProgress({ getItem: () => value }, 'alice', 'n5', 'a', 2);
    assert.deepEqual(progress, { sentence: 0, completed: false, ruby: true });
  }
  const storage = { getItem() { throw new Error('blocked'); }, setItem() { throw new Error('quota'); } };
  assert.equal(loadReadingProgress(storage, 'alice', 'n5', 'a', 2).sentence, 0);
  assert.equal(saveReadingProgress(storage, 'alice', 'n5', 'a', { sentence: 0, ruby: true, completed: false }), false);
});
