import { test } from 'node:test';
import assert from 'node:assert/strict';
import { reviewRounds, timedReviews } from '../src/lib/review-round.ts';

test('offer distinct review lengths within the selected queue', () => {
  assert.deepEqual(reviewRounds(0), []);
  assert.deepEqual(reviewRounds(1), [1]);
  assert.deepEqual(reviewRounds(7), [5, 7]);
  assert.deepEqual(reviewRounds(20), [5, 10, 20]);
  assert.deepEqual(reviewRounds(220), [5, 10, 20]);
});

test('use measured pace only when available and cap time budgets at the due count', () => {
  assert.deepEqual(timedReviews(220), []);
  assert.deepEqual(timedReviews(0, 12), []);
  assert.deepEqual(timedReviews(220, 12), [25, 50, 100]);
  assert.deepEqual(timedReviews(40, 12), [25, 40]);
  assert.deepEqual(timedReviews(3, 12), [3]);
});
