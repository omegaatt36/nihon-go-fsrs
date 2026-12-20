// A short session strings today's open drill steps into one guided run: each
// step is an ordinary capped round, and only the last one ends in a summary.
// Grading and scheduling stay with the server; this keeps the run's order and
// per-step tally, so a reload or an early exit can still report the whole run.

import type { Miss } from './session.ts';

/** One drill step of today's plan that a short session can take. */
export interface StepCandidate {
  name: string;
  href: string;
  /** Questions the step still needs to reach its goal. */
  left: number;
  /** Due reviews have no goal of their own, so they take only a short slice. */
  review?: boolean;
}

export interface GuideStep {
  name: string;
  href: string;
  /** First attempts this step asks. */
  count: number;
  correct: number;
  total: number;
  misses: Miss[];
  /** The step had nothing to ask when it was reached. */
  skipped?: boolean;
}

export interface Guide {
  steps: GuideStep[];
  /** The step being practised; equal to steps.length once every step has run. */
  index: number;
}

/** First attempts one short session asks at most, so a beginner finishes in a few minutes. */
export const SESSION_QUESTIONS = 20;
/** Due reviews one short session takes, however many are due. */
export const SESSION_REVIEWS = 5;

/**
 * Picks the steps of a short session in plan order. Each step asks what it
 * still needs, cut to what is left of the session; a step that would get
 * nothing waits for the next session.
 */
export function planSession(candidates: readonly StepCandidate[], limit = SESSION_QUESTIONS): GuideStep[] {
  const steps: GuideStep[] = [];
  let room = limit;
  for (const candidate of candidates) {
    const count = Math.min(candidate.left, room, candidate.review ? SESSION_REVIEWS : Infinity);
    if (count < 1) continue;
    steps.push({ name: candidate.name, href: candidate.href, count, correct: 0, total: 0, misses: [] });
    room -= count;
  }
  return steps;
}

export const sessionMinutes = [3, 8, 15] as const;
export const defaultSecondsPerAnswer = 30;

// A time choice changes only this run. Outside a textbook the learner can
// practise past the daily goal, but an open lesson keeps its own step limits.
export function planTimedSession(
  candidates: readonly StepCandidate[],
  minutes: typeof sessionMinutes[number],
  pace: number,
  practice?: Pick<StepCandidate, 'name' | 'href'>,
): GuideStep[] {
  const seconds = pace > 0 ? pace : defaultSecondsPerAnswer;
  const limit = Math.min(SESSION_QUESTIONS, Math.max(1, Math.floor(minutes * 60 / seconds)));
  if (!practice) return planSession(candidates, limit);
  return planSession([...candidates.filter(step => step.review), { ...practice, left: limit }], limit);
}

/** Records the current step's tally and moves on to the next step. */
export function recordStep(guide: Guide, tally: { correct: number; total: number }, misses: readonly Miss[], skipped = false): Guide {
  const steps = guide.steps.map((step, i) =>
    i === guide.index ? { ...step, correct: tally.correct, total: tally.total, misses: [...misses], ...(skipped ? { skipped } : {}) } : step,
  );
  return { steps, index: guide.index + 1 };
}

export function currentStep(guide: Guide | undefined): GuideStep | undefined {
  return guide?.steps[guide.index];
}

/** The whole run's first attempts and misses, each miss once, for the session summary. */
export function guideTotals(guide: Guide): { correct: number; total: number; misses: Miss[] } {
  const misses = new Map<string, Miss>();
  let correct = 0;
  let total = 0;
  for (const step of guide.steps) {
    correct += step.correct;
    total += step.total;
    for (const miss of step.misses) misses.set(JSON.stringify([miss.kind, miss.key, miss.direction]), miss);
  }
  return { correct, total, misses: [...misses.values()] };
}

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null;
const isCount = (value: unknown): value is number => Number.isInteger(value) && (value as number) >= 0;
const isMiss = (value: unknown): value is Miss =>
  isRecord(value) && typeof value.kind === 'string' && typeof value.key === 'string' && typeof value.direction === 'string';

function isStep(value: unknown): value is GuideStep {
  if (!isRecord(value) || typeof value.name !== 'string' || typeof value.href !== 'string' || !value.href.startsWith('/ui/')) return false;
  if (!isCount(value.count) || !isCount(value.correct) || !isCount(value.total) || value.correct > value.total) return false;
  return Array.isArray(value.misses) && value.misses.every(isMiss) && (value.skipped === undefined || typeof value.skipped === 'boolean');
}

/** A stored run comes from this browser's storage, which a stale build or a hand edit may have changed. */
export function isGuide(value: unknown): value is Guide {
  return isRecord(value) && Array.isArray(value.steps) && value.steps.length > 0 && value.steps.every(isStep) &&
    isCount(value.index) && value.index <= value.steps.length;
}

/** The run's first attempts so far: the finished steps and the round in progress. */
export function soFar(guide: Guide | undefined, round: { correct: number; total: number }): { correct: number; total: number } {
  if (!guide) return { correct: round.correct, total: round.total };
  const done = guide.steps.slice(0, guide.index);
  return {
    correct: done.reduce((sum, step) => sum + step.correct, round.correct),
    total: done.reduce((sum, step) => sum + step.total, round.total),
  };
}
