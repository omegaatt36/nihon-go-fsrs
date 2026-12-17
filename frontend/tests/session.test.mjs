import { test } from 'node:test';
import assert from 'node:assert/strict';
import { Session } from '../src/lib/session.ts';
const item = { kind: 'kana', key: 'あ', direction: 'forward' };
const other = (key) => ({ ...item, key });

test('each missed item returns after three intervening answers, including misses', () => {
  const session = new Session();
  session.record(false, item);
  session.record(false, other('い'));
  session.record(true, other('う'));
  assert.equal(session.nextRetry(), undefined);
  session.record(false, other('え'));
  assert.deepEqual(session.nextRetry(), item);
  assert.equal(session.nextRetry(), undefined);
  session.record(true, item, true);
  assert.deepEqual(session.nextRetry(), other('い'));
  assert.equal(session.total, 4);
  assert.equal(session.correct, 1);
});

test('round end drains immature retries and a failed retry is not queued again', () => {
  const session = new Session();
  session.record(false, item);
  assert.equal(session.pendingRetries, 1);
  assert.deepEqual(session.nextRetry(true), item);
  session.record(false, item, true);
  assert.equal(session.nextRetry(true), undefined);
  assert.equal(session.total, 1);
  assert.equal(session.correct, 0);
  assert.equal(session.pendingRetries, 0);
});

test('summary and retry queue distinguish directions while deduplicating identical cards', () => {
  const session = new Session();
  session.record(false, item);
  session.record(false, item);
  const reverse = { ...item, direction: 'reverse' };
  session.record(false, reverse);
  assert.deepEqual([...session.misses.values()], [item, reverse]);
  assert.equal(session.pendingRetries, 2);
});

test('a retry request failure can restore the selected retry', () => {
  const session = new Session();
  session.record(false, item);
  const retry = session.nextRetry(true);
  session.restoreRetry(retry);
  assert.deepEqual(session.nextRetry(true), item);
});

test('a restored session keeps its score, misses and pending retries', () => {
  const session = new Session();
  session.record(false, item);
  session.record(true, other('い'));
  session.record(false, other('う'));
  session.record(true, other('え'));
  assert.deepEqual(session.nextRetry(), item);

  const restored = Session.restore(JSON.parse(JSON.stringify(session.snapshot())));
  assert.equal(restored.total, 4);
  assert.equal(restored.correct, 2);
  assert.equal(restored.streak, 1);
  assert.deepEqual([...restored.misses.values()], [item, other('う')]);
  assert.equal(restored.pendingRetries, 1);
  // A miss already retried before the reload is not queued a second time.
  restored.record(false, item);
  assert.equal(restored.hasRetry(item), false);
  assert.deepEqual(restored.nextRetry(true), other('う'));
});
