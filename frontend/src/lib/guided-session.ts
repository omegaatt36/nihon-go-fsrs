
import type { Miss } from './session.ts';

export interface StepCandidate {
  name: string;
  href: string;
  left: number;
  review?: boolean;
}

export interface GuideStep {
  name: string;
  href: string;
  count: number;
  correct: number;
  total: number;
  misses: Miss[];
  skipped?: boolean;
}

export interface Guide {
  steps: GuideStep[];
  index: number;
}

export const SESSION_QUESTIONS = 20;
export const REVIEW_BACKLOG = 30;

export function reviewRoom(due: number, limit: number): number {
  return Math.min(due, Math.ceil(limit * (due >= REVIEW_BACKLOG ? 3 / 4 : 1 / 2)));
}

export function planSession(candidates: readonly StepCandidate[], limit = SESSION_QUESTIONS): GuideStep[] {
  const steps: GuideStep[] = [];
  const ordered = [...candidates.filter(c => c.review), ...candidates.filter(c => !c.review)];
  const newWaits = ordered.some(c => !c.review && c.left > 0);
  let room = limit;
  for (const candidate of ordered) {
    const count = Math.min(candidate.left, room, candidate.review && newWaits ? reviewRoom(candidate.left, limit) : Infinity);
    if (count < 1) continue;
    steps.push({ name: candidate.name, href: candidate.href, count, correct: 0, total: 0, misses: [] });
    room -= count;
  }
  return steps;
}

export const sessionMinutes = [3, 8, 15] as const;
export const defaultSecondsPerAnswer = 30;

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

export function recordStep(guide: Guide, tally: { correct: number; total: number }, misses: readonly Miss[], skipped = false): Guide {
  const steps = guide.steps.map((step, i) =>
    i === guide.index ? { ...step, correct: tally.correct, total: tally.total, misses: [...misses], ...(skipped ? { skipped } : {}) } : step,
  );
  return { steps, index: guide.index + 1 };
}

export function currentStep(guide: Guide | undefined): GuideStep | undefined {
  return guide?.steps[guide.index];
}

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

export function isGuide(value: unknown): value is Guide {
  return isRecord(value) && Array.isArray(value.steps) && value.steps.length > 0 && value.steps.every(isStep) &&
    isCount(value.index) && value.index <= value.steps.length;
}

export function soFar(guide: Guide | undefined, round: { correct: number; total: number }): { correct: number; total: number } {
  if (!guide) return { correct: round.correct, total: round.total };
  const done = guide.steps.slice(0, guide.index);
  return {
    correct: done.reduce((sum, step) => sum + step.correct, round.correct),
    total: done.reduce((sum, step) => sum + step.total, round.total),
  };
}
