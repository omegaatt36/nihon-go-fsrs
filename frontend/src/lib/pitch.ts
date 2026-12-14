// Pitch-accent contours.
// An accent number is 0 for flat (low, then high) or n for a fall after the
// n-th mora (1 is high first).

export interface Mora { text: string; high: boolean; step: boolean }

const SMALL_KANA = new Set('ゃゅょぁぃぅぇぉャュョァィゥェォ');

// A small kana folds into the mora before it (きょ, フォ); every other kana,
// the long-vowel mark and the sokuon included, is a mora of its own.
export function morae(kana: string): string[] {
  const out: string[] = [];
  for (const ch of kana) {
    if (SMALL_KANA.has(ch) && out.length > 0) out[out.length - 1] += ch;
    else out.push(ch);
  }
  return out;
}

// Whether mora i (0-based) is high under accent `drop`.
export function isHigh(i: number, drop: number): boolean {
  if (i === 0) return drop === 1;
  return drop === 0 || i < drop;
}

// The accents that fit a reading of `moraCount` morae: one past the last mora
// is a mistake in the deck.
export function accents(pitch: readonly number[] | null | undefined, moraCount: number): number[] {
  return (pitch ?? []).filter((n) => Number.isInteger(n) && n >= 0 && n <= moraCount);
}

// The contour of accent `drop` over the morae: each mora's level, and whether
// the level changes after it. An accent on the last mora also falls after it,
// which is how a word that drops on its particle (尾高) differs from a flat one.
export function contour(parts: readonly string[], drop: number): Mora[] {
  return parts.map((text, i) => {
    const high = isHigh(i, drop);
    const next = i + 1 < parts.length ? isHigh(i + 1, drop) : drop === parts.length && high ? false : high;
    return { text, high, step: next !== high };
  });
}

export type AccentType = 'heiban' | 'atamadaka' | 'odaka' | 'nakadaka';

export function accentType(drop: number, moraCount: number): AccentType {
  if (drop === 0) return 'heiban';
  if (drop === 1) return 'atamadaka';
  return drop === moraCount ? 'odaka' : 'nakadaka';
}

export function accentName(drop: number, moraCount: number): string {
  if (drop === 0) return '平板';
  if (drop === 1) return '頭高';
  return drop === moraCount ? '尾高' : '中高';
}
