import { test } from 'node:test';
import assert from 'node:assert/strict';
import { formatClock, percentOf, splitBlank } from '../src/lib/mock.ts';

test('a sentence prompt splits at its blank and a word prompt does not', () => {
  assert.deepEqual(splitBlank('毎朝パンを◯ます。'), { before: '毎朝パンを', after: 'ます。' });
  assert.deepEqual(splitBlank('◯は学生です。'), { before: '', after: 'は学生です。' });
  assert.equal(splitBlank('学校'), null);
});

test('the clock shows minutes and seconds, and hours past an hour', () => {
  for (const [seconds, want] of [[0, '0:00'], [9.8, '0:09'], [65, '1:05'], [3600 + 62, '1:01:02'], [-3, '0:00']]) {
    assert.equal(formatClock(seconds), want);
  }
});

test('percent rounds and survives an empty total', () => {
  assert.equal(percentOf(2, 3), 67);
  assert.equal(percentOf(0, 0), 0);
  assert.equal(percentOf(27, 27), 100);
});
