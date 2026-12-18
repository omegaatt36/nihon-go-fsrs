import { test } from 'node:test';
import assert from 'node:assert/strict';
import { NEXT_LINE_CHOICES, nextLineQuestions } from '../src/lib/dialogue.ts';

const line = (JA, Speaker = '') => ({ Speaker, JA, ZH: '' });

test('every line with a line after it asks for that line among others of the dialogue', () => {
  const lines = ['あ。', 'い。', 'う。', 'え。', 'お。', 'か。'].map((t) => line(t));
  const questions = nextLineQuestions(lines, () => 0.3);
  assert.equal(questions.length, lines.length - 1);
  for (const q of questions) {
    assert.equal(q.choices[q.answer], lines[q.prompt + 1].JA);
    assert.equal(q.choices.length, NEXT_LINE_CHOICES);
    assert.equal(new Set(q.choices).size, q.choices.length);
    assert.ok(!q.choices.includes(lines[q.prompt].JA), 'the line just heard is not a choice');
  }
});

test('a short dialogue offers fewer choices and drops a question with none to pick from', () => {
  const questions = nextLineQuestions([line('はい。', 'A'), line('いいえ。', 'B'), line('はい。', 'A')], () => 0);
  // After はい。 comes いいえ。, and the only other line is the one just heard.
  assert.deepEqual(questions, []);
  const three = nextLineQuestions([line('こんにちは。'), line('お元気ですか。'), line('元気です。')], () => 0);
  assert.equal(three.length, 2);
  assert.ok(three.every((q) => q.choices.length === 2));
});

test('a dialogue too short to take turns has no drill', () => {
  assert.deepEqual(nextLineQuestions([line('こんにちは。')]), []);
  assert.deepEqual(nextLineQuestions([]), []);
});
