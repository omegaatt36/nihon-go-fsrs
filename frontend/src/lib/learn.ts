import type { Kind, Question } from './models.ts';

/** What a learn card reads aloud when it opens: the item the learner is about to be asked. */
export function learnClip(kind: Kind, q: Question): { audio: string; text: string } {
  if (kind === 'grammar') return { audio: q.Example?.Audio ?? '', text: q.Example?.JA ?? '' };
  if (kind === 'vocab') return { audio: q.Word?.Audio ?? '', text: q.Word?.Kana ?? '' };
  return { audio: q.Audio ?? '', text: q.Answer };
}
