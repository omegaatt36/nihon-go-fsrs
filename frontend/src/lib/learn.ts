import type { Kind, Question } from './models.ts';

export function learnClip(kind: Kind, q: Question): { audio: string; text: string } {
  if (kind === 'grammar') return { audio: q.Example?.Audio ?? '', text: q.Example?.JA ?? '' };
  if (kind === 'vocab') return { audio: q.Word?.Audio ?? '', text: q.Word?.Kana ?? '' };
  if (kind === 'lesson_cloze') return { audio: '', text: q.Speech ?? '' };
  return { audio: q.Audio ?? '', text: q.Answer };
}
