import type { DialogueLine } from './models';

export interface NextLineQuestion {
  prompt: number;
  choices: string[];
  answer: number;
}

export const NEXT_LINE_CHOICES = 4;

export function nextLineQuestions(lines: DialogueLine[], random: () => number = Math.random): NextLineQuestion[] {
  const texts = [...new Set(lines.map((l) => l.JA))];
  const questions: NextLineQuestion[] = [];
  for (let i = 0; i + 1 < lines.length; i++) {
    const right = lines[i + 1].JA;
    const others = shuffle(texts.filter((t) => t !== right && t !== lines[i].JA), random).slice(0, NEXT_LINE_CHOICES - 1);
    if (!others.length) continue;
    const choices = shuffle([right, ...others], random);
    questions.push({ prompt: i, choices, answer: choices.indexOf(right) });
  }
  return questions;
}

function shuffle<T>(items: T[], random: () => number): T[] {
  const out = items.slice();
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}
