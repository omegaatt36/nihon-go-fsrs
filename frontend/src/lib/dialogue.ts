import type { DialogueLine } from './models';

/** One "what comes next?" question: hear line `prompt`, then pick the line that follows it. */
export interface NextLineQuestion {
  prompt: number;
  /** The candidate next lines, in display order. */
  choices: string[];
  /** The index in choices of the line that really follows. */
  answer: number;
}

/** The most choices a question offers, the right one included. */
export const NEXT_LINE_CHOICES = 4;

/**
 * Builds the next-line drill for a dialogue: one question per line that has a
 * line after it, with the real next line and up to three other lines of the
 * same dialogue as choices. A question with nothing to choose between is left
 * out, so a dialogue whose lines all read the same has no drill.
 */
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
