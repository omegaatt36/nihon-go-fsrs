
import { type Guide, isGuide } from './guided-session.ts';
import type { Miss, SessionState } from './session.ts';

export interface RoundSnapshot {
  href: string;
  url?: string;
  limit?: number;
  session: SessionState;
  skipped: string[];
  day: string;
  guide?: Guide;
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
  }
}

export function clearRound(account: string): void {
  try {
    localStorage.removeItem(PREFIX + account);
  } catch {
  }
}

export function loadRound(account: string, today = localDay()): RoundSnapshot | undefined {
  let stored: unknown;
  try {
    const raw = localStorage.getItem(PREFIX + account);
    stored = raw ? JSON.parse(raw) : undefined;
  } catch {
    return undefined;
  }
  if (!isRound(stored) || stored.day !== today) return undefined;
  if (stored.session.total < 1 && !(stored.guide && stored.guide.index > 0)) return undefined;
  return stored;
}

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null;
const isCount = (value: unknown): value is number => Number.isInteger(value) && (value as number) >= 0;
const isStrings = (value: unknown): value is string[] => Array.isArray(value) && value.every((item) => typeof item === 'string');
const isMiss = (value: unknown): value is Miss =>
  isRecord(value) && typeof value.kind === 'string' && typeof value.key === 'string' && typeof value.direction === 'string';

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
