// An unfinished practice round, kept in this browser so that closing the Mini
// App or reloading the page does not throw away the round's tally. Answers are
// graded and scheduled by the server as they happen; only the round's own
// bookkeeping (score, misses, pending retries) lives here.

import { type Guide, isGuide } from './guided-session.ts';
import type { Miss, SessionState } from './session.ts';

export interface RoundSnapshot {
  /** The URL that serves the round's next new question. */
  href: string;
  /** The page the round was on, so reloading that page picks the round up instead of starting over. */
  url?: string;
  /** Set when the round came from today's plan, which caps its length. */
  limit?: number;
  session: SessionState;
  /** Due cards skipped for technical reasons, so the round does not serve them again. */
  skipped: string[];
  /** The local day the round was last answered; a round left on an earlier day is dropped. */
  day: string;
  /** Set when the round is one step of a short session. */
  guide?: Guide;
  /** When the round, or its short session, began, so its summary can tell what it added. */
  started?: string;
}

const PREFIX = 'nihongo_round_v1:';

export function localDay(date = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

export function saveRound(account: string, round: RoundSnapshot): void {
  try {
    localStorage.setItem(PREFIX + account, JSON.stringify(round));
  } catch {
    // WebViews may disable storage; the round then lasts for this visit only.
  }
}

export function clearRound(account: string): void {
  try {
    localStorage.removeItem(PREFIX + account);
  } catch {
    // Nothing was stored.
  }
}

/** Returns today's unfinished round for the account, or undefined when there is none or it cannot be trusted. */
export function loadRound(account: string, today = localDay()): RoundSnapshot | undefined {
  let stored: unknown;
  try {
    const raw = localStorage.getItem(PREFIX + account);
    stored = raw ? JSON.parse(raw) : undefined;
  } catch {
    return undefined;
  }
  if (!isRound(stored) || stored.day !== today) return undefined;
  // A short session that has finished a step is worth picking up before its next step's first answer.
  if (stored.session.total < 1 && !(stored.guide && stored.guide.index > 0)) return undefined;
  return stored;
}

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null;
const isCount = (value: unknown): value is number => Number.isInteger(value) && (value as number) >= 0;
const isStrings = (value: unknown): value is string[] => Array.isArray(value) && value.every((item) => typeof item === 'string');
const isMiss = (value: unknown): value is Miss =>
  isRecord(value) && typeof value.kind === 'string' && typeof value.key === 'string' && typeof value.direction === 'string';

// A stale or hand-edited entry must not break the home screen or the round.
function isRound(value: unknown): value is RoundSnapshot {
  if (!isRecord(value) || typeof value.href !== 'string' || !value.href.startsWith('/ui/') || typeof value.day !== 'string') return false;
  if (value.limit !== undefined && !isCount(value.limit)) return false;
  if (value.url !== undefined && typeof value.url !== 'string') return false;
  if (value.guide !== undefined && !isGuide(value.guide)) return false;
  if (value.started !== undefined && typeof value.started !== 'string') return false;
  if (!isStrings(value.skipped)) return false;
  const s = value.session;
  if (!isRecord(s) || !isCount(s.total) || !isCount(s.correct) || !isCount(s.streak) || !isCount(s.answers) || s.correct > s.total) return false;
  if (!Array.isArray(s.misses) || !s.misses.every(isMiss) || !isStrings(s.retried)) return false;
  return Array.isArray(s.queue) && s.queue.every((entry) => isRecord(entry) && isMiss(entry.miss) && isCount(entry.after));
}
