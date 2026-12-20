import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SESSION_QUESTIONS, SESSION_REVIEWS, guideTotals, isGuide, planSession, recordStep, soFar } from '../src/lib/guided-session.ts';

const lessonDay = [
  { name: 'Words', href: '/ui/quiz?kind=vocab', left: 5 },
  { name: 'Grammar', href: '/ui/quiz?kind=grammar', left: 3 },
  { name: 'Sentences', href: '/ui/quiz?kind=sentence', left: 3 },
  { name: 'Order', href: '/ui/quiz?kind=order', left: 3 },
  { name: 'Review', href: '/ui/quiz?kind=due', left: 40, review: true },
];

test('a short session keeps plan order and takes only a slice of the due reviews', () => {
  const steps = planSession(lessonDay);
  assert.deepEqual(steps.map((s) => [s.name, s.count]), [['Words', 5], ['Grammar', 3], ['Sentences', 3], ['Order', 3], ['Review', SESSION_REVIEWS]]);
  assert.ok(steps.reduce((sum, s) => sum + s.count, 0) <= SESSION_QUESTIONS);
});

test('steps past the session length wait for the next session', () => {
  const steps = planSession(lessonDay, 9);
  assert.deepEqual(steps.map((s) => [s.name, s.count]), [['Words', 5], ['Grammar', 3], ['Sentences', 1]]);
});

test('a step with nothing left is passed over', () => {
  assert.deepEqual(planSession([{ name: 'Words', href: '/ui/quiz', left: 0 }, { name: 'Review', href: '/ui/quiz?kind=due', left: 2, review: true }]).map((s) => s.name), ['Review']);
  assert.deepEqual(planSession([]), []);
});

const miss = (key) => ({ kind: 'vocab', key, direction: 'forward' });

test('each step keeps its own tally and the totals count a miss once', () => {
  let guide = { steps: planSession(lessonDay.slice(0, 3)), index: 0 };
  guide = recordStep(guide, { correct: 4, total: 5 }, [miss('猫')]);
  guide = recordStep(guide, { correct: 0, total: 0 }, [], true);
  assert.equal(guide.index, 2);
  assert.deepEqual(soFar(guide, { correct: 1, total: 2 }), { correct: 5, total: 7 });
  guide = recordStep(guide, { correct: 1, total: 3 }, [miss('猫'), miss('犬')]);
  assert.equal(guide.steps[1].skipped, true);
  assert.deepEqual(guideTotals(guide), { correct: 5, total: 8, misses: [miss('猫'), miss('犬')] });
  assert.deepEqual(soFar(undefined, { correct: 1, total: 2 }), { correct: 1, total: 2 });
});

test('a stored run must be well formed', () => {
  const guide = { steps: planSession(lessonDay.slice(0, 2)), index: 1 };
  assert.equal(isGuide(guide), true);
  assert.equal(isGuide({ steps: [], index: 0 }), false);
  assert.equal(isGuide({ ...guide, index: 3 }), false);
  assert.equal(isGuide({ ...guide, steps: [{ ...guide.steps[0], href: 'https://example.com' }] }), false);
  assert.equal(isGuide({ ...guide, steps: [{ ...guide.steps[0], correct: 2, total: 1 }] }), false);
});
