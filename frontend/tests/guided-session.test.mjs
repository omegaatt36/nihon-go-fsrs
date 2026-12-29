import { test } from 'node:test';
import assert from 'node:assert/strict';
import { REVIEW_BACKLOG, SESSION_QUESTIONS, guideTotals, isGuide, planSession, planTimedSession, recordStep, soFar } from '../src/lib/guided-session.ts';

const lessonDay = [
  { name: 'Words', href: '/ui/quiz?kind=vocab', left: 5 },
  { name: 'Grammar', href: '/ui/quiz?kind=grammar', left: 3 },
  { name: 'Sentences', href: '/ui/quiz?kind=sentence', left: 3 },
  { name: 'Order', href: '/ui/quiz?kind=order', left: 3 },
  { name: 'Review', href: '/ui/quiz?kind=due', left: 40, review: true },
];

const withReviews = (left) => lessonDay.map((step) => step.review ? { ...step, left } : step);

test('a short session reviews first, then keeps plan order for the new steps', () => {
  const steps = planSession(withReviews(8));
  assert.deepEqual(steps.map((s) => [s.name, s.count]), [['Review', 8], ['Words', 5], ['Grammar', 3], ['Sentences', 3], ['Order', 1]]);
  assert.equal(steps.reduce((sum, s) => sum + s.count, 0), SESSION_QUESTIONS);
});

test('due reviews take half a session, or all of it in a backlog', () => {
  assert.deepEqual(planSession(withReviews(REVIEW_BACKLOG - 1)).map((s) => [s.name, s.count]), [['Review', 10], ['Words', 5], ['Grammar', 3], ['Sentences', 2]]);
  assert.deepEqual(planSession(withReviews(REVIEW_BACKLOG)).map((s) => [s.name, s.count]), [['Review', SESSION_QUESTIONS]]);
});

test('reviews also take the room that the new steps leave', () => {
  const steps = planSession([{ name: 'Words', href: '/ui/quiz?kind=vocab', left: 3 }, { name: 'Review', href: '/ui/quiz?kind=due', left: 25, review: true }]);
  assert.deepEqual(steps.map((s) => [s.name, s.count]), [['Review', 17], ['Words', 3]]);
});

test('with no new step left the reviews take the whole session', () => {
  assert.deepEqual(planSession([{ name: 'Words', href: '/ui/quiz', left: 0 }, { name: 'Review', href: '/ui/quiz?kind=due', left: 40, review: true }]).map((s) => s.count), [SESSION_QUESTIONS]);
});

test('steps past the session length wait for the next session', () => {
  const steps = planSession(lessonDay.slice(0, 4), 9);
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


test('time choices use today’s pace or the 30-second estimate and keep the session cap', () => {
  const practice = { name: 'Practice', href: '/ui/quiz?kind=kana', left: 5 };
  const plan = (minutes, pace) => planTimedSession([practice], minutes, pace, practice);
  assert.deepEqual([3, 8, 15].map(min => plan(min, 0)[0].count), [6, 16, SESSION_QUESTIONS]);
  assert.equal(plan(3, 50)[0].count, 3);
  assert.equal(plan(8, 20)[0].count, SESSION_QUESTIONS);
  assert.equal(planSession([practice])[0].count, 5, 'time choices must not change the daily step');
});

test('a timed lesson respects the remaining work and review share, including after resume', () => {
  const day = withReviews(20);
  const steps = planTimedSession(day, 8, 40);
  assert.deepEqual(steps.map(s => [s.name, s.count]), [['Review', 6], ['Words', 5], ['Grammar', 1]]);
  const resumed = JSON.parse(JSON.stringify({ steps, index: 1 }));
  assert.ok(isGuide(resumed));
  assert.deepEqual(resumed.steps, steps);
  assert.deepEqual(planTimedSession(day, 15, 5), planSession(day));
});

test('extra practice follows a short review step without duplicating reviews', () => {
  const practice = { name: 'Practice', href: '/ui/quiz?kind=kana' };
  const review = { name: 'Review', href: '/ui/quiz?kind=due', left: 12, review: true };
  const steps = planTimedSession([review], 3, 30, practice);
  assert.deepEqual(steps.map(s => [s.href, s.count]), [[review.href, 3], [practice.href, 3]]);
  assert.deepEqual(planTimedSession([review], 3, 60, practice).map(s => s.count), [2, 1]);
});
