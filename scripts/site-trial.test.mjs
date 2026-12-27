import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { draw, outcome } from '../site/trial.js';

const rules = JSON.parse(readFileSync(new URL('../site/trial.json', import.meta.url), 'utf8'));

test('asks each rule before and after it is shown, never with the same kanji', () => {
  for (let i = 0; i < 200; i++) {
    const { before, after } = draw(rules);
    const count = (questions, rule) => questions.filter(question => question.rule === rule.id).length;
    for (const rule of rules) assert.deepEqual([count(before, rule), count(after, rule)], [2, 3]);
    const chars = [...before, ...after].map(question => question.char);
    assert.equal(new Set(chars).size, chars.length);
    assert.equal(new Set(before.map(question => question.answer)).size, before.length, 'one first guess would answer another');
  }
});

test('offers four readings with the answer among them, not always in one place', () => {
  const places = new Set();
  for (let i = 0; i < 50; i++) {
    for (const question of Object.values(draw(rules)).flat()) {
      assert.equal(new Set(question.options).size, 4);
      assert.ok(question.options.includes(question.answer));
      places.add(question.options.indexOf(question.answer));
    }
  }
  assert.equal(places.size, 4);
});

test('compares shares of right answers, not counts', () => {
  const answered = (right, total) => Array.from({ length: total }, (_, i) => ({ answer: 'ン', picked: i < right ? 'ン' : 'ツ' }));
  assert.equal(outcome(answered(2, 4), answered(5, 6)), 'better');
  assert.equal(outcome(answered(3, 4), answered(4, 6)), 'same');
  assert.equal(outcome(answered(4, 4), answered(6, 6)), 'perfect');
  assert.equal(outcome(answered(4, 4), answered(5, 6)), 'same');
});
