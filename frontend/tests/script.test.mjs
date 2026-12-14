import { test } from 'node:test';
import assert from 'node:assert/strict';
import { answerScript } from '../src/lib/romaji.ts';

test('romaji typing is previewed as kana only when the expected answer is pure kana', () => {
  assert.equal(answerScript('いいえ'), 'hiragana');
  assert.equal(answerScript('テープ'), 'katakana');
  assert.equal(answerScript('は'), 'hiragana');
  assert.equal(answerScript('泳ぐ'), null);
  assert.equal(answerScript('ha'), null);
  assert.equal(answerScript(''), null);
});
