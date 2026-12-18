import type { HomeData, Kind, Track } from './models.ts';

/**
 * The track the home screen shows: the learner's saved focus while it still
 * exists, else the server's suggestion, else the first one. A deleted textbook
 * thus falls back instead of leaving the screen empty, and a focus saved on
 * one volume finds the series that volume joined.
 */
export function pickTrack(tracks: readonly Track[] | null | undefined, focus: string, fallback: string): Track | undefined {
  if (!tracks?.length) return undefined;
  const named = (id: string) => tracks.find((t) => t.ID === id || t.Aliases?.includes(id));
  return named(focus) ?? named(fallback) ?? tracks[0];
}

/** "1–3" for a course's lessons up to the current one, or "1" when it is the first. */
export function lessonRange(current: number): string {
  return current > 1 ? `1–${current}` : '1';
}

/**
 * What today's plan is built from, shared by the home screen and a plan round's
 * summary so both show the same next step: the focused track, the cards due in
 * the kinds the learner reviews, and whether they have not started yet.
 */
export function planInputs(data: HomeData, reviewKinds: readonly Kind[], focus: string): { track: Track | undefined; due: number; beginner: boolean } {
  const kinds = new Set(reviewKinds);
  const due = data.Cards
    .filter((card) => card.Due.Show && card.Due.Count > 0 && kinds.has(card.Kind))
    .reduce((sum, card) => sum + card.Due.Count, 0);
  return { track: pickTrack(data.Tracks, focus, data.DefaultTrack), due, beginner: data.LearningState === 'new' };
}
