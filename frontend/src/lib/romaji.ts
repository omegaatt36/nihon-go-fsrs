// Conversion rules use the kana table supplied by the Go bootstrap API.
import type { KanaEntry } from './models.ts';

// Sokuon consonants (Hepburn): c, f, h, k, p, r, s, t, w. We don't enumerate
// them — `tch` / `ssh` aren't used here; we accept any consonant doubled.
const VOWELS = new Set(["a", "i", "u", "e", "o", "y"]);
// Small-vowel y-stubs (きゃ / しゃ / ちゃ / etc.) are encoded in domain.All
// already (きゃ has romaji "kya", しゃ has "sha" etc.), so the converter only
// needs to look them up after splitting off the leading consonant.

// buildTable turns the [{h, k, r}] injected list into a longest-romaji-first
// lookup so `sha` resolves before `s` + `ha`, etc.
function buildTable(entries: KanaEntry[]): { map: Map<string, KanaEntry>; keys: string[] } {
  const map = new Map<string, KanaEntry>();
  for (const e of entries) {
    if (!e || !e.h || !e.k || !e.r) continue;
    // First write wins; domain.All is source-full and has no romaji collisions
    // the UI cares about (zu / du both exist in Japanese dictionaries but the
    // practice table only carries one each).
    if (!map.has(e.r)) map.set(e.r, e);
  }
  // Sort romaji keys by length descending for greedy matching.
  const keys = [...map.keys()].sort((a, b) => b.length - a.length);
  return { map, keys };
}

// romajiToKana converts a Hepburn romaji string into hiragana or katakana,
// depending on mode ("hiragana" / "katakana"). Anything it cannot parse is
// preserved verbatim (spaces, capital letters, punctuation), so a partial
// input like `ka` is returned as `か` and `ka ` as `か ` — no swallowed
// characters. Chōonpu is emitted as ー only in katakana mode; in hiragana
// long vowels must be spelled out by the learner (no chōonpu exists).
export function romajiToKana(input: string, mode: string, tableEntries?: KanaEntry[]): string {
  if (!input) return "";
  const mode_ = mode === "katakana" ? "k" : "h";
  const t = buildTable(tableEntries || []);
  const out: string[] = [];
  let i = 0;
  const s = input.toLowerCase();
  while (i < s.length) {
    const ch = s[i];

    // Chōonpu: ASCII '-' → ー, but only in katakana mode. Hiragana never
    // uses the long-vowel mark.
    if (ch === "-") {
      if (mode_ === "k") out.push("ー");
      else out.push("-");
      i++;
      continue;
    }

    // Trailing n-quicks: 'nn' or 'n' before a consonant / EOF → ん / ン.
    // The apostrophe escape `n'` keeps the n as a consonant and starts the
    // next mora at the vowel (e.g. `kin'ya` → きんや, not きにゃ).
    if (ch === "n") {
      const next = s[i + 1] ?? "";
      if (next === "n") {
        // An `nn` inside a longer n-run (`konnnichiwa`, the IME habit of
        // typing nn for one ん) collapses to a single ん and consumes both
        // letters — otherwise the run emitted ん per n. A plain two-n run
        // (`konnichi`) still splits as ん + ni, since there the second n is
        // the onset of the next mora.
        if (s[i + 2] === "n") {
          out.push(mode_ === "k" ? "ン" : "ん");
          i += 2;
          continue;
        }
        out.push(mode_ === "k" ? "ン" : "ん");
        // Consume only the first n as ん; the second n falls through to the
        // greedy lookup or to the EOF / next-consonant branch, so `konnichi`
        // resolves as こ + ん + に + ち, not こ + ん + い + ち.
        i += 1;
        continue;
      }
      if (next === "" || isConsonant(next)) {
        out.push(mode_ === "k" ? "ン" : "ん");
        i += 1;
        continue;
      }
      if (next === "'") {
        // `n'` — emit ん (one mora of the syllabic nasal) and skip the apostrophe.
        out.push(mode_ === "k" ? "ン" : "ん");
        i += 2;
        continue;
      }
      // n before vowel (na/ni/nu/ne/no) and n before y (nya/nyu/nyo) fall
      // through to the greedy lookup below.
    }

    // Greedy longest-match. The table carries two- and three-mora
    // syllables like `kya`, `sha`, `tsu`, so this is what resolves them.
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

    // Sokuon: a doubled consonant that the table couldn't resolve into a
    // two-mora reading (e.g. `kk` from `katte`) inserts a small tsu and we
    // retry the lookup from the next consonant. Skip if the duplicated
    // letter is n (handled above) or a vowel.
    if (isConsonant(ch) && s[i + 1] === ch) {
      out.push(mode_ === "k" ? "ッ" : "っ");
      i += 1;
      continue;
    }

    // Verbatim passthrough: spaces, capital-letter remainder (we already
    // lowercased the working copy but the table lookup is intentionally
    // case-sensitive Hepburn), punctuation. Keeping the original character
    // (not its lowercased twin) preserves the user's intent for non-Japanese
    // runs like trailing spaces or stray ASCII.
    out.push(input[i]);
    i++;
  }
  return out.join("");
}

function isConsonant(c: string | undefined): boolean {
  return !!c && /[bcdfghjklmprstwz]/.test(c);
}
/**
 * The script a typed answer is expected in when it is pure kana, so romaji
 * typing can be previewed as kana; null when the answer holds kanji, latin
 * letters or anything else the learner must enter as is.
 */
export function answerScript(answer: string): 'hiragana' | 'katakana' | null {
  if (!/^[ぁ-ゖァ-ヶー]+$/.test(answer)) return null;
  return /^[ァ-ヶ]/.test(answer) ? 'katakana' : 'hiragana';
}
