/** Larger than any subtitle file, also one with fonts inside, and smaller than a video picked by mistake. */
export const MAX_SUBTITLE_BYTES = 20 * 1024 * 1024;

export type SubtitleProblem = 'tooLarge' | 'notSubtitles' | 'noJapanese';

interface Cue { start: number; end: number; lines: string[] }

/** Seconds between two cues that still count as one: a sign or a rolling caption is written as a chain of cues. */
const CHAIN_GAP = 0.1;

const KANA = /[ぁ-ゖァ-ヺ]/;
const HAN = /\p{Script=Han}/u;
/** A speaker, a sound, or the reading after a kanji. */
const BRACKETED = /[（(［[【][^）)\]］】]*[）)\]］】]/g;

/** Takes the Japanese lines out of a subtitle file, one utterance per line. */
export function readSubtitles(bytes: Uint8Array): { lines: string[] } | { problem: SubtitleProblem } {
  if (bytes.length > MAX_SUBTITLE_BYTES) return { problem: 'tooLarge' };
  const cues = parseCues(decode(bytes));
  if (!cues) return { problem: 'notSubtitles' };
  const lines = japaneseLines(cues);
  return lines.some((line) => KANA.test(line)) ? { lines } : { problem: 'noJapanese' };
}

/** Names a text after its file, without release tags, the extension and a language code. */
export function subtitleTitle(fileName: string): string {
  const name = fileName.replace(/\.[^.]*$/, '').replace(/\.(?:ja|jp|jpn|ja-jp)$/i, '');
  const title = name.replace(/\[[^\]]*\]/g, ' ').replace(/\s+/g, ' ').trim();
  return [...(title || name)].slice(0, 80).join('');
}

/** Older Japanese subtitles come in Shift_JIS or EUC-JP and never say so. */
function decode(bytes: Uint8Array): string {
  const as = (encoding: string, fatal = false) => new TextDecoder(encoding, { fatal }).decode(bytes);
  const utf16 = utf16Encoding(bytes);
  if (utf16) return as(utf16);
  try { return as('utf-8', true); } catch { /* another encoding, or a damaged file */ }
  const score = (text: string) => (text.match(/[ぁ-ゖァ-ヺ]/g)?.length ?? 0) - (text.match(/\uFFFD/g)?.length ?? 0);
  return ['utf-8', 'shift_jis', 'euc-jp'].map((encoding) => as(encoding)).reduce((best, text) => (score(text) > score(best) ? text : best));
}

function utf16Encoding(bytes: Uint8Array): 'utf-16le' | 'utf-16be' | undefined {
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return 'utf-16le';
  if (bytes[0] === 0xfe && bytes[1] === 0xff) return 'utf-16be';
  // Without a byte order mark, the zero half of the first digits and line breaks tells.
  const zero = bytes.subarray(0, 1000).indexOf(0);
  if (zero < 0) return undefined;
  return zero % 2 ? 'utf-16le' : 'utf-16be';
}

/** Undefined when text is in none of the three formats. */
function parseCues(text: string): Cue[] | undefined {
  const rows = text.split(/\r\n|\r|\n/);
  const cues = rows.some((row) => /^\s*\[Events\]/i.test(row)) ? parseASS(rows) : parseTimed(rows, /^\uFEFF?WEBVTT/.test(text));
  // ASS keeps its events in the order they were typed.
  return cues.length ? cues.sort((a, b) => a.start - b.start) : undefined;
}

function seconds(clock: string): number {
  return clock.trim().replace(',', '.').split(':').reduce((total, part) => total * 60 + (Number(part) || 0), 0);
}

function parseASS(rows: string[]): Cue[] {
  const cues: Cue[] = [];
  let fields = ['layer', 'start', 'end', 'style', 'name', 'marginl', 'marginr', 'marginv', 'effect', 'text'];
  let inEvents = false;
  for (const row of rows) {
    if (/^\s*\[.+\]\s*$/.test(row)) inEvents = /^\s*\[Events\]/i.test(row);
    const [, kind, rest] = /^\s*(Format|Dialogue)\s*:(.*)$/i.exec(row) ?? [];
    if (!inEvents || !kind) continue;
    if (kind.toLowerCase() === 'format') { fields = rest.split(',').map((field) => field.trim().toLowerCase()); continue; }
    const values = rest.split(',');
    const field = (name: string) => values[fields.indexOf(name)] ?? '';
    // Aegisub writes an animated song syllable by syllable, each one marked fx.
    if (field('effect').trim().toLowerCase() === 'fx') continue;
    // The text comes last, so its own commas are not separators.
    cues.push({ start: seconds(field('start')), end: seconds(field('end')), lines: assLines(values.slice(fields.length - 1).join(',')) });
  }
  return cues;
}

function assLines(text: string): string[] {
  return text
    // \p1 starts a drawing, which lasts until \p0.
    .replace(/\{[^}]*\\p[1-9][^}]*\}.*?(?=\{[^}]*\\p0[^}]*\}|$)/g, '')
    .replace(/\{[^}]*\}/g, '')
    .replace(/\\h/g, ' ')
    .split(/\\[Nn]/);
}

/** Reads SRT and WebVTT, which differ in what may stand outside a cue. */
function parseTimed(rows: string[], vtt: boolean): Cue[] {
  const cues: Cue[] = [];
  let cue: Cue | undefined;
  for (const row of rows) {
    const [, start, end] = /^\s*((?:\d+:)?\d+:\d+[,.]\d+)\s*-->\s*((?:\d+:)?\d+:\d+[,.]\d+)/.exec(row) ?? [];
    if (start) {
      // The cue's number was read as the last line of the one before.
      if (cue && /^\s*\d+\s*$/.test(cue.lines.at(-1) ?? '')) cue.lines.pop();
      cue = { start: seconds(start), end: seconds(end), lines: [] };
      cues.push(cue);
    } else if (!row.trim()) {
      // A blank line ends a WebVTT cue, and a comment or a style can follow. In
      // SRT it can stand between two lines of one cue.
      if (vtt) cue = undefined;
    } else cue?.lines.push(row);
  }
  for (const { lines } of cues) lines.splice(0, lines.length, ...plain(lines.join('\n')).split('\n'));
  return cues;
}

const ENTITIES: Record<string, string> = { amp: '&', lt: '<', gt: '>', nbsp: ' ', lrm: '', rlm: '' };

function plain(text: string): string {
  return text
    .replace(/<r[tp][^>]*>[^<]*(?:<\/r[tp]>)?/gi, '')
    .replace(/<\/?[a-z\d][^>]*>|\{\\[^}]*\}/gi, '')
    .replace(/&(amp|lt|gt|nbsp|lrm|rlm);/g, (_, name: string) => ENTITIES[name]);
}

function japaneseLines(cues: Cue[]): string[] {
  const shown = new Map<string, number>();
  for (const cue of cues) {
    cue.lines = cue.lines.map(normalize).filter((line) => {
      if (!line) return false;
      const until = shown.get(line);
      shown.set(line, Math.max(until ?? 0, cue.end));
      return until === undefined || cue.start > until + CHAIN_GAP;
    });
  }
  const spoken = (line: string) => line.replace(BRACKETED, '');
  const all = cues.flatMap((cue) => cue.lines.map(spoken));
  const kana = all.filter((line) => KANA.test(line)).length;
  const hanOnly = all.filter((line) => HAN.test(line) && !KANA.test(line)).length;
  // Few Japanese lines do without kana, so many of them are a Chinese translation.
  const bilingual = hanOnly * 2 > kana;
  const wanted = (line: string) => KANA.test(line) || (!bilingual && HAN.test(line));
  return cues.flatMap((cue) => utterances(cue.lines.filter((line) => wanted(spoken(line))))).map(tidy).filter(wanted);
}

function normalize(line: string): string {
  return line
    .replace(/[\u200B-\u200F\u202A-\u202E\u2060-\u2069\uFEFF\uE000-\uF8FF]/g, '')
    .replace(/[\uFF61-\uFF9F]+/g, (halfWidth) => halfWidth.normalize('NFKC'))
    .trim();
}

/** Joins the lines of one cue that were only wrapped; a dash or a name in brackets starts another speaker. */
function utterances(lines: string[]): string[] {
  const out: string[] = [];
  for (const line of lines) {
    if (out.length && !/^[-－‐–—―（(［[【]/.test(line)) out[out.length - 1] += `　${line}`;
    else out.push(line);
  }
  return out;
}

function tidy(line: string): string {
  return line
    .replace(BRACKETED, '')
    // Notes, caption arrows, and the brackets around a thought.
    .replace(/[♩-♯→➡⇒＜＞〈〉《》≪≫]/g, '')
    .replace(/^[\s\-－‐–—―]+/, '')
    .replace(/^[^\s：。、！？「]{1,10}：/, '')
    .replace(/\s{2,}/g, '　')
    .trim();
}
