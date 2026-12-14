import type { Track } from './models.ts';

/**
 * The track the home screen shows: the learner's saved focus while it still
 * exists, else the server's suggestion, else the first one. A deleted textbook
 * thus falls back instead of leaving the screen empty.
 */
export function pickTrack(tracks: readonly Track[] | null | undefined, focus: string, fallback: string): Track | undefined {
  if (!tracks?.length) return undefined;
  return tracks.find((t) => t.ID === focus) ?? tracks.find((t) => t.ID === fallback) ?? tracks[0];
}

/** "1–3" for a course's lessons up to the current one, or "1" when it is the first. */
export function lessonRange(current: number): string {
  return current > 1 ? `1–${current}` : '1';
}
