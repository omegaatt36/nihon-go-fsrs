import { test } from 'node:test';
import assert from 'node:assert/strict';
import { accentName, accents, contour, isHigh, morae } from '../src/lib/pitch.ts';

const shape = (n, drop) => Array.from({ length: n }, (_, i) => (isHigh(i, drop) ? 'H' : 'L')).join('');

test('the four accent types have their contours', () => {
  assert.equal(shape(3, 0), 'LHH', '平板: low, then high without a fall');
  assert.equal(shape(3, 1), 'HLL', '頭高: high first, then down');
  assert.equal(shape(4, 2), 'LHLL', '中高: up, then down in the middle');
  assert.equal(shape(3, 3), 'LHH', '尾高: flat until the particle');
  assert.equal(shape(2, 2), 'LH');
  assert.equal(shape(1, 1), 'H');
  assert.equal(shape(1, 0), 'L');
});

test('small kana share the mora before them', () => {
  assert.deepEqual(morae('きょうフォーク'), ['きょ', 'う', 'フォ', 'ー', 'ク']);
  assert.deepEqual(morae('がっこう'), ['が', 'っ', 'こ', 'う']);
  assert.deepEqual(morae('ゃ'), ['ゃ']);
  assert.deepEqual(morae(''), []);
});

test('only accents that fit the reading are kept', () => {
  assert.deepEqual(accents([0, 2], 3), [0, 2]);
  assert.deepEqual(accents([4, 1], 3), [1]);
  assert.deepEqual(accents([0, 1, 2, 3], 4), [0, 1, 2, 3]);
  assert.deepEqual(accents(undefined, 3), []);
  assert.deepEqual(accents(null, 3), []);
});

test('a contour steps wherever the level changes', () => {
  const marks = (kana, drop) => contour(morae(kana), drop).map((m) => `${m.high ? 'H' : 'L'}${m.step ? '|' : ''}`).join(' ');
  assert.equal(marks('はし', 1), 'H| L', '箸: high, then down');
  assert.equal(marks('はし', 2), 'L| H|', '橋: up, and down after the last mora');
  assert.equal(marks('はし', 0), 'L| H', '端: up, and flat after');
  assert.equal(marks('さくら', 0), 'L| H H');
  assert.equal(marks('あたま', 3), 'L| H H|');
  assert.equal(marks('こころ', 2), 'L| H| L');
  assert.equal(marks('あ', 1), 'H|', 'a single high mora also falls after');
  assert.equal(marks('あ', 0), 'L');
});

test('accent types are named by where the fall lands', () => {
  assert.equal(accentName(0, 3), '平板');
  assert.equal(accentName(1, 3), '頭高');
  assert.equal(accentName(2, 4), '中高');
  assert.equal(accentName(4, 4), '尾高');
});
