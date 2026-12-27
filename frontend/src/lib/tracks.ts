import type { HomeData, Kind, Track } from './models.ts';

export function pickTrack(tracks: readonly Track[] | null | undefined, focus: string, fallback: string): Track | undefined {
  if (!tracks?.length) return undefined;
  const named = (id: string) => tracks.find((t) => t.ID === id || t.Aliases?.includes(id));
  return named(focus) ?? named(fallback) ?? tracks[0];
}

export function lessonRange(current: number): string {
  return current > 1 ? `1–${current}` : '1';
}

export function planInputs(data: HomeData, reviewOff: readonly Kind[], focus: string): { track: Track | undefined; due: number; beginner: boolean } {
  const due = data.Cards
    .filter((card) => card.Due.Show && card.Due.Count > 0 && !reviewOff.includes(card.Kind))
    .reduce((sum, card) => sum + card.Due.Count, 0);
  return { track: pickTrack(data.Tracks, focus, data.DefaultTrack), due, beginner: data.LearningState === 'new' };
}
