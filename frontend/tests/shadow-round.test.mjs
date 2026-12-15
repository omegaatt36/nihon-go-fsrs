import { test } from 'node:test';
import assert from 'node:assert/strict';
import { startRound, rateSentence, difficult } from '../src/lib/shadow-round.ts';

test('a round starts at the selected sentence and wraps exactly once', () => {
  let round = startRound(3, 2);
  assert.deepEqual(round.queue, [2, 0, 1]);
  round = rateSentence(round, 'hard');
  assert.deepEqual(round.queue, [0, 1]);
  assert.deepEqual(difficult(round), [2]);
  round = rateSentence(rateSentence(round, 'good'), 'again');
  assert.deepEqual(round.queue, []);
  assert.equal(rateSentence(round, 'good'), round);
  assert.deepEqual(difficult(round), [1, 2]);
  round = { ...round, queue: difficult(round) };
  round = rateSentence(rateSentence(round, 'good'), 'good');
  assert.deepEqual(difficult(round), []);
  assert.deepEqual(round.ratings, ['good', 'good', 'good']);
});

test('a one-sentence round finishes after one rating', () => {
  const round = rateSentence(startRound(1, 0), 'again');
  assert.deepEqual(round.queue, []);
  assert.deepEqual(difficult(round), [0]);
});
