import type { KanaEntry } from './models.ts';

const VOWELS = new Set(["a", "i", "u", "e", "o", "y"]);

function buildTable(entries: KanaEntry[]): { map: Map<string, KanaEntry>; keys: string[] } {
  const map = new Map<string, KanaEntry>();
  for (const e of entries) {
    if (!e || !e.h || !e.k || !e.r) continue;
    if (!map.has(e.r)) map.set(e.r, e);
  }
  const keys = [...map.keys()].sort((a, b) => b.length - a.length);
  return { map, keys };
}

export function romajiToKana(input: string, mode: string, tableEntries?: KanaEntry[]): string {
  if (!input) return "";
  const mode_ = mode === "katakana" ? "k" : "h";
  const t = buildTable(tableEntries || []);
  const out: string[] = [];
  let i = 0;
  const s = input.toLowerCase();
  while (i < s.length) {
    const ch = s[i];

    if (ch === "-") {
      if (mode_ === "k") out.push("ー");
      else out.push("-");
      i++;
      continue;
    }

    if (ch === "n") {
      const next = s[i + 1] ?? "";
      if (next === "n") {
        if (s[i + 2] === "n") {
          out.push(mode_ === "k" ? "ン" : "ん");
          i += 2;
          continue;
        }
        out.push(mode_ === "k" ? "ン" : "ん");
        i += 1;
        continue;
      }
      if (next === "" || isConsonant(next)) {
        out.push(mode_ === "k" ? "ン" : "ん");
        i += 1;
        continue;
      }
      if (next === "'") {
        out.push(mode_ === "k" ? "ン" : "ん");
        i += 2;
        continue;
      }
    }

    let matched: string | null = null;
    for (const key of t.keys) {
      if (key && s.startsWith(key, i)) {
        matched = key;
        break;
      }
    }
    if (matched) {
      const entry = t.map.get(matched)!;
      out.push(mode_ === "k" ? entry.k : entry.h);
      i += matched.length;
      continue;
    }

    if (isConsonant(ch) && s[i + 1] === ch) {
      out.push(mode_ === "k" ? "ッ" : "っ");
      i += 1;
      continue;
    }

    out.push(input[i]);
    i++;
  }
  return out.join("");
}

function isConsonant(c: string | undefined): boolean {
  return !!c && /[bcdfghjklmprstwz]/.test(c);
}
export function answerScript(answer: string): 'hiragana' | 'katakana' | null {
  if (!/^[ぁ-ゖァ-ヶー]+$/.test(answer)) return null;
  return /^[ァ-ヶ]/.test(answer) ? 'katakana' : 'hiragana';
}
