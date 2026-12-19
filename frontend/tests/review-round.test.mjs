import { test } from 'node:test';
import assert from 'node:assert/strict';
import { reviewRounds } from '../src/lib/review-round.ts';

test('offer distinct review lengths within the selected queue', () => {
  assert.deepEqual(reviewRounds(0), []);
  assert.deepEqual(reviewRounds(1), [1]);
  assert.deepEqual(reviewRounds(7), [5, 7]);
  assert.deepEqual(reviewRounds(20), [5, 10, 20]);
  assert.deepEqual(reviewRounds(220), [5, 10, 20]);
});
