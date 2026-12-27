import { normalizeLocalePref, type LocalePref } from './i18n.ts';
import type { BuiltinKind, Kind } from './models.ts';

export type Input = 'choice' | 'type';

/** How a drill over words asks: 'mixed' plays learned items too, any other direction leaves listening out. */
export interface WordDrillSettings {
  direction: string;
  input: Input;
}

export interface Settings {
  kana: { mode: string; direction: string; set: string; input: Input };
  vocab: { direction: string; set: string; input: Input };
  verb: { form: string; set: string };
  adjective: { form: string; set: string };
  particle: { set: string };
  cloze: { set: string; input: Input };
  /** The textbook sentence drill follows each textbook's current lesson: 'mixed' adds listening to learned sentences, 'zh_ja' keeps to translations. */
  sentence: { direction: string };
  /** The grammar drill has no options; it follows the textbook's current lesson too. */
  grammar: Record<string, never>;
  /** The word-order drill follows the textbook's current lesson too. */
  order: Record<string, never>;
  counter: { group: string };
  kanji: { direction: string; set: string };
  /** The on'yomi drill has no options; every rule keeps its own schedule. */
  onyomi: Record<string, never>;
  /** The lesson word drill follows each textbook's current lesson. */
  lesson_word: WordDrillSettings;
  /** The drills the study app brought, by kind; one the learner never set is missing. */
  app_drills: Record<string, WordDrillSettings>;
}

export const KINDS: readonly BuiltinKind[] = ['kana', 'vocab', 'verb', 'adjective', 'particle', 'cloze', 'sentence', 'grammar', 'order', 'counter', 'kanji', 'onyomi', 'lesson_word'];

// Preferences used to list the drills to review instead of the ones left out. The drills here
// existed before the adjective drill: a list holding all of them was saved as "every drill",
// so a drill added later is not left out for missing from it.
const ORIGINAL_KINDS: readonly BuiltinKind[] = ['kana', 'vocab', 'verb', 'particle', 'cloze'];

export interface Prefs {
  autoAudio: boolean;
  autoNext: boolean;
  /** Questions per round; 0 means no limit. */
  sessionLength: number;
  /** Drills left out of Today's Review; they keep their progress but stay out of the queue. */
  reviewOff: Kind[];
  /** The home screen's training focus, a track ID such as "n5" or "course:3"; empty until picked. */
  focus: string;
  /** Preferred UI language; empty follows Telegram/browser settings. */
  locale: LocalePref;
}

export const SESSION_LENGTHS = [10, 20, 0] as const;

const defaultWordDrill: WordDrillSettings = { direction: 'mixed', input: 'choice' };

export const defaultSettings: Settings = {
  kana: { mode: 'hiragana', direction: 'forward', set: 'seion', input: 'choice' },
  vocab: { direction: 'kanji_to_reading', set: 'n5', input: 'choice' },
  verb: { form: 'masu', set: 'n5' },
  adjective: { form: 'negative', set: 'n5' },
  particle: { set: 'n5' },
  cloze: { set: 'n5', input: 'choice' },
  sentence: { direction: 'mixed' },
  grammar: {},
  order: {},
  counter: { group: 'all' },
  kanji: { direction: 'read', set: 'n5' },
  onyomi: {},
  lesson_word: defaultWordDrill,
  app_drills: {},
};

export const defaultPrefs: Prefs = { autoAudio: true, autoNext: false, sessionLength: 10, reviewOff: [], focus: '', locale: '' };

const SETTINGS_KEY = 'nihongo_settings_v2';
const PREFS_KEY = 'nihongo_prefs_v2';

function read(key: string): unknown {
  try {
    const raw = localStorage.getItem(key);
    return raw ? JSON.parse(raw) : undefined;
  } catch {
    return undefined;
  }
}

function write(key: string, value: unknown): void {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // WebViews may disable storage; settings then last for this visit only.
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

/** Keeps a stored value only when it has the type of its default, so a stale or edited entry cannot break a screen. */
function merge<T extends object>(defaults: T, stored: unknown): T {
  const out = { ...defaults };
  if (!isRecord(stored)) return out;
  for (const key of Object.keys(defaults) as (keyof T)[]) {
    const value = stored[key as string];
    if (typeof value === typeof defaults[key] && value !== '') out[key] = value as T[keyof T];
  }
  return out;
}

/** Merges a server or localStorage value over the defaults, ignoring extra and mistyped fields. */
export function normalizeSettings(stored: unknown): Settings {
  const section = (key: keyof Settings) => (isRecord(stored) ? stored[key] : undefined);
  return {
    kana: merge(defaultSettings.kana, section('kana')),
    vocab: merge(defaultSettings.vocab, section('vocab')),
    verb: merge(defaultSettings.verb, section('verb')),
    adjective: merge(defaultSettings.adjective, section('adjective')),
    particle: merge(defaultSettings.particle, section('particle')),
    cloze: merge(defaultSettings.cloze, section('cloze')),
    sentence: merge(defaultSettings.sentence, section('sentence')),
    grammar: {},
    order: {},
    counter: merge(defaultSettings.counter, section('counter')),
    kanji: merge(defaultSettings.kanji, section('kanji')),
    onyomi: {},
    lesson_word: merge(defaultWordDrill, section('lesson_word')),
    app_drills: Object.fromEntries(Object.entries(section('app_drills') ?? {}).map(([kind, drill]) => [kind, merge(defaultWordDrill, drill)])),
  };
}

export function loadSettings(): Settings {
  return normalizeSettings(read(SETTINGS_KEY));
}

export function saveSettings(settings: Settings): void {
  write(SETTINGS_KEY, settings);
}

export function normalizePrefs(stored: unknown): Prefs {
  const prefs = merge(defaultPrefs, stored);
  const sessionLength = (SESSION_LENGTHS as readonly number[]).includes(prefs.sessionLength) ? prefs.sessionLength : defaultPrefs.sessionLength;
  return { ...prefs, locale: normalizeLocalePref(prefs.locale), sessionLength, reviewOff: storedReviewOff(stored) };
}

function storedReviewOff(stored: unknown): Kind[] {
  if (!isRecord(stored)) return [];
  if (Array.isArray(stored.reviewOff)) return [...new Set(stored.reviewOff.filter((kind) => typeof kind === 'string'))] as Kind[];
  const listed = stored.reviewKinds;
  if (!Array.isArray(listed) || ORIGINAL_KINDS.every((kind) => listed.includes(kind))) return [];
  return KINDS.filter((kind) => !listed.includes(kind));
}

export function loadPrefs(): Prefs {
  return normalizePrefs(read(PREFS_KEY));
}

export function savePrefs(prefs: Prefs): void {
  write(PREFS_KEY, prefs);
}

/** The settings of the lesson word drill or a drill the study app brought. */
export function wordDrillSettings(settings: Settings, kind: Kind): WordDrillSettings {
  return kind === 'lesson_word' ? settings.lesson_word : settings.app_drills[kind] ?? defaultWordDrill;
}

/**
 * Whether the quiz URL can ask for a typed answer in this drill and direction. A lesson word or
 * an app's own question says itself that it can be typed, so its URL never does.
 */
export function canType(kind: Kind, direction?: string): boolean {
  if (kind === 'kana') return direction !== 'writing';
  if (kind === 'cloze') return true;
  return kind === 'vocab' && direction !== 'reading_to_meaning' && !isListening(direction);
}

/** Whether the question's prompt is its audio clip, so answers wait until it has played. */
export function isListening(direction?: string): boolean {
  return direction === 'listening' || direction === 'listening_to_word';
}

export function quizHref(settings: Settings, kind: Kind): string {
  const params = new URLSearchParams({ kind });
  const s = (KINDS as readonly string[]).includes(kind) ? settings[kind as BuiltinKind] : wordDrillSettings(settings, kind);
  for (const [key, value] of Object.entries(s)) {
    if (key === 'input' && !canType(kind, 'direction' in s ? s.direction : undefined)) continue;
    params.set(key, value);
  }
  return `/ui/quiz?${params}`;
}

/** The vocabulary drill on one JLPT level, keeping the learner's direction and input mode. */
export function wordPathHref(settings: Settings, set: string): string {
  return quizHref({ ...settings, vocab: { ...settings.vocab, set } }, 'vocab');
}

/** Starts an end-of-lesson check; the server stamps the start on the first question's NextHref. */
export function lessonCheckHref(course: number, lesson: number): string {
  return `/ui/quiz?${new URLSearchParams({ kind: 'checkpoint', course: String(course), lesson: String(lesson) })}`;
}

/** Starts a round over the mistakes notebook; the server stamps the start as for a check. */
export function mistakesHref(): string {
  return '/ui/quiz?kind=mistakes';
}

/** A lesson check or a notebook round sets its own length, whatever the session length. */
export function isFixedRoundHref(href: string): boolean {
  const kind = new URL(href, 'http://nihongo.local').searchParams.get('kind');
  return kind === 'checkpoint' || kind === 'mistakes';
}

/** The vocabulary drill over a textbook's lessons: every lesson up to `lesson`, or that lesson alone. */
export function courseHref(settings: Settings, course: number, lesson: number, only = false): string {
  const params = new URLSearchParams(quizHref(settings, 'vocab').split('?')[1]);
  params.set('set', 'all');
  params.set('course', String(course));
  params.set('lesson', String(lesson));
  if (only) params.set('scope', 'only');
  return `/ui/quiz?${params}`;
}

/** The textbook sentence drill over a textbook's lessons: every lesson up to `lesson`, or that lesson alone. */
export function courseSentenceHref(settings: Settings, course: number, lesson: number, only = false): string {
  const params = new URLSearchParams({ kind: 'sentence', ...settings.sentence, course: String(course), lesson: String(lesson) });
  if (only) params.set('scope', 'only');
  return `/ui/quiz?${params}`;
}

/** The same round without its listening questions, for a device that turned out not to play one. */
export function withoutListening(href: string): string {
  const url = new URL(href, 'http://nihongo.local');
  if (url.searchParams.get('direction') !== 'mixed') return href;
  url.searchParams.delete('direction');
  return url.pathname + url.search;
}

/** The lesson word drill over a textbook's lessons: every lesson up to `lesson`, or that lesson alone. */
export function courseLessonWordHref(settings: Settings, course: number, lesson: number, only = false): string {
  const params = new URLSearchParams({ kind: 'lesson_word', direction: settings.lesson_word.direction, course: String(course), lesson: String(lesson) });
  if (only) params.set('scope', 'only');
  return `/ui/quiz?${params}`;
}

/** The grammar drill over a textbook's lessons: every lesson up to `lesson`, or that lesson alone. */
export function courseGrammarHref(course: number, lesson: number, only = false): string {
  const params = new URLSearchParams({ kind: 'grammar', course: String(course), lesson: String(lesson) });
  if (only) params.set('scope', 'only');
  return `/ui/quiz?${params}`;
}

/** The word-order drill over a textbook's lessons: every lesson up to `lesson`, or that lesson alone. */
export function courseOrderHref(course: number, lesson: number, only = false): string {
  const params = new URLSearchParams({ kind: 'order', course: String(course), lesson: String(lesson) });
  if (only) params.set('scope', 'only');
  return `/ui/quiz?${params}`;
}

/**
 * The mixed review queue over the drills the server offers, without the ones left out. The
 * server serves every drill when none is named, and rejects the name of one it does not offer.
 */
export function reviewHref(offered: readonly Kind[], off: readonly Kind[]): string {
  const params = new URLSearchParams({ kind: 'due' });
  const kinds = offered.filter((kind) => !off.includes(kind));
  if (kinds.length < offered.length) for (const kind of kinds) params.append('only', kind);
  return `/ui/quiz?${params}`;
}

// Go encodes maps with alphabetically sorted keys, so the label tables arrive as
// "all, n1, n2 …" and "all, dakuon, gaikoku, seion, yoon". A learner expects the
// teaching order, which only the frontend knows.
const ORDER: Record<string, string[]> = {
  mode: ['hiragana', 'katakana'],
  direction: ['forward', 'reverse', 'listening', 'writing'],
  set: ['seion', 'dakuon', 'yoon', 'gaikoku', 'all'],
  vdir: ['by_shape', 'kanji_to_reading', 'reading_to_meaning', 'meaning_to_reading', 'listening', 'listening_to_word'],
  vset: ['n5', 'n4', 'n3', 'n2', 'n1', 'all'],
  vbform: ['masu', 'te', 'ta', 'nai', 'potential', 'volitional', 'conditional', 'passive', 'causative'],
  adjform: ['negative', 'past', 'past_negative', 'te', 'adverb', 'conditional'],
  cgroup: ['all', 'things', 'time', 'numbers'],
  kdir: ['read', 'pick', 'write'],
};

/** The options of one label group as [value, label] pairs in teaching order. */
export function optionsOf(labels: Record<string, Record<string, string>>, group: string): [string, string][] {
  const table = labels[group] ?? {};
  const order = ORDER[group] ?? [];
  const rank = (key: string) => (order.includes(key) ? order.indexOf(key) : order.length);
  return Object.entries(table).sort(([a], [b]) => rank(a) - rank(b));
}
