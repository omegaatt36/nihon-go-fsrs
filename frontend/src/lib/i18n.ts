import en from './locales/en.json' with { type: 'json' };
import zhTW from './locales/zh-TW.json' with { type: 'json' };
import type { Labels, ReadingSource, Track } from './models.ts';

export type Locale = 'en' | 'zh-TW';
export type LocalePref = '' | Locale;
export type MessageKey = keyof typeof en;

export const SUPPORTED_LOCALES: readonly Locale[] = ['en', 'zh-TW'];

export const LOCALE_NAMES: Record<Locale, string> = {
  en: 'English',
  'zh-TW': '正體中文',
};

export const CATALOGS: Record<Locale, Record<MessageKey, string>> = {
  en,
  'zh-TW': zhTW as Record<MessageKey, string>,
};

export function normalizeLocalePref(raw: unknown): LocalePref {
  return raw === 'en' || raw === 'zh-TW' ? raw : '';
}

function resolveTag(tag: string | undefined): Locale | null {
  if (!tag) return null;
  const lower = tag.trim().toLowerCase();
  if (lower === 'zh' || lower.startsWith('zh-') || lower.startsWith('zh_')) return 'zh-TW';
  if (lower === 'en' || lower.startsWith('en-') || lower.startsWith('en_')) return 'en';
  return null;
}

export function detectLocale(preferred?: string, telegramLang?: string, browserLangs?: readonly string[]): Locale {
  const pref = normalizeLocalePref(preferred);
  if (pref) return pref;
  const tg = resolveTag(telegramLang);
  if (tg) return tg;
  const navList = browserLangs ?? (typeof navigator !== 'undefined' ? (navigator.languages?.length ? navigator.languages : [navigator.language]) : []);
  for (const tag of navList) {
    const resolved = resolveTag(tag);
    if (resolved) return resolved;
  }
  return 'en';
}

export function htmlLang(locale: Locale): string {
  return locale === 'zh-TW' ? 'zh-Hant' : 'en';
}

export function formatMessage(locale: Locale, key: MessageKey, params?: Record<string, string | number>): string {
  const template = CATALOGS[locale]?.[key] ?? en[key] ?? String(key);
  if (!params) return template;
  return template.replace(/\{([a-zA-Z0-9_]+)\}/g, (full, name: string) => (name in params ? String(params[name]) : full));
}

function groupFromKeys(locale: Locale, prefix: string, keys: readonly string[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const key of keys) {
    out[key] = formatMessage(locale, `${prefix}${key}` as MessageKey);
  }
  return out;
}

export function localizedLabels(locale: Locale, fallback?: Labels): Labels {
  return {
    ...fallback,
    mode: { ...fallback?.mode, ...groupFromKeys(locale, 'labels.mode.', ['hiragana', 'katakana']) },
    direction: { ...fallback?.direction, ...groupFromKeys(locale, 'labels.direction.', ['forward', 'reverse', 'listening', 'writing']) },
    set: { ...fallback?.set, ...groupFromKeys(locale, 'labels.set.', ['seion', 'dakuon', 'yoon', 'gaikoku', 'all']) },
    vdir: { ...fallback?.vdir, ...groupFromKeys(locale, 'labels.vdir.', ['by_shape', 'kanji_to_reading', 'reading_to_meaning', 'meaning_to_reading', 'listening', 'listening_to_word']) },
    vset: { ...fallback?.vset, ...groupFromKeys(locale, 'labels.vset.', ['n5', 'n4', 'n3', 'n2', 'n1', 'all']) },
    vbform: { ...fallback?.vbform, ...groupFromKeys(locale, 'labels.vbform.', ['masu', 'te', 'ta', 'nai', 'potential', 'volitional', 'conditional', 'passive', 'causative']) },
    adjform: { ...fallback?.adjform, ...groupFromKeys(locale, 'labels.adjform.', ['negative', 'past', 'past_negative', 'te', 'adverb', 'conditional']) },
    cgroup: { ...fallback?.cgroup, ...groupFromKeys(locale, 'labels.cgroup.', ['all', 'things', 'time', 'numbers']) },
    kdir: { ...fallback?.kdir, ...groupFromKeys(locale, 'labels.kdir.', ['read', 'pick', 'write']) },
    ui: {
      ...fallback?.ui,
      ...groupFromKeys(locale, 'kind.', ['kana', 'vocab', 'verb', 'adjective', 'particle', 'cloze', 'sentence', 'grammar', 'order', 'counter', 'kanji', 'onyomi', 'lesson_word']),
      ...groupFromKeys(locale, 'labels.ui.', ['inputTag', 'questions', 'streak', 'sessionEnd', 'verdictCorrect', 'verdictIncorrect']),
      netError: formatMessage(locale, 'error.network'),
    },
  };
}

export function localizedWeekday(dateISO: string, locale: Locale, fallback = ''): string {
  if (/^\d{4}-\d{2}-\d{2}$/.test(dateISO)) {
    const day = new Date(`${dateISO}T12:00:00Z`).getUTCDay();
    if (Number.isInteger(day) && day >= 0 && day <= 6) {
      return formatMessage(locale, `weekday.${day}` as MessageKey);
    }
  }
  return fallback;
}

export function localizedTrackShort(track: Track, locale: Locale): string {
  if (track.Words) return track.Words.Label;
  if (track.Short === '我的課本') return formatMessage(locale, 'home.track.myTextbook');
  const vol = /^第 (\d+) 冊$/.exec(track.Short);
  if (vol) return formatMessage(locale, 'home.track.volume', { n: vol[1] });
  return track.Short;
}

export function localizedReviewLabel(label: string, locale: Locale): string {
  const m = /^第 (\d+) 課：/.exec(label);
  if (!m) return label;
  return formatMessage(locale, 'review.grammarLessonPrefix', { lesson: m[1] }) + label.slice(m[0].length);
}

export function localizedAdjClass(classKey: string | undefined, classLabel: string | undefined, locale: Locale): string {
  if (classKey === 'na' || classLabel === 'な形容詞') return formatMessage(locale, 'adjClass.na');
  if (classKey === 'i' || classLabel === 'い形容詞') return formatMessage(locale, 'adjClass.i');
  return classLabel ?? '';
}

const COUNTER_KEYS = new Set(['つ', '人', '台', '枚', '冊', '本', '杯', '個', '頭', '匹', '回', '階', '歳', '時', '分', '月', '日']);

/** The kanji's gloss in the learner's language, falling back to the other one a data pack may carry alone. */
export function localizedKanjiMeaning(kanji: { Meaning: string; MeaningEN: string } | undefined, locale: Locale): string {
  if (!kanji) return '';
  return locale === 'zh-TW' ? kanji.Meaning || kanji.MeaningEN : kanji.MeaningEN || kanji.Meaning;
}

/**
 * Short gloss of a word in the interface language: the English gloss in English
 * when the word has one, else the gloss it was written with.
 */
export function localizedWordGloss(word: { Simple: string; SimpleEN?: string }, locale: Locale): string {
  return locale === 'en' && word.SimpleEN ? word.SimpleEN : word.Simple;
}

/**
 * Gloss shown on a kanji prompt before answering: strips any clause that
 * contains the answer character itself so Chinese meanings like "山" or "日；太陽"
 * never leak the kanji to pick or write.
 */
export function kanjiPromptMeaning(kanji: { Char: string; Meaning: string; MeaningEN: string } | undefined, locale: Locale): string {
  if (!kanji) return '';
  const sep = locale === 'zh-TW' ? '；' : '; ';
  const safeMeaning = (raw: string): string => {
    if (!raw) return '';
    return raw
      .split(/[；;、,，]/)
      .map((part) => part.trim())
      .filter((part) => part !== '' && (!kanji.Char || !part.includes(kanji.Char)))
      .join(sep);
  };
  if (locale === 'zh-TW') return safeMeaning(kanji.Meaning) || safeMeaning(kanji.MeaningEN);
  return safeMeaning(kanji.MeaningEN) || safeMeaning(kanji.Meaning);
}

export function localizedCounterMeaning(counter: string | undefined, fallbackMeaning: string | undefined, locale: Locale): string {
  if (counter && COUNTER_KEYS.has(counter)) {
    return formatMessage(locale, `counter.meaning.${counter}` as MessageKey);
  }
  if (counter === '' || fallbackMeaning === '數字') {
    return formatMessage(locale, 'counter.meaning.number');
  }
  return fallbackMeaning ?? '';
}

export function localizedReadingSource(source: ReadingSource, locale: Locale): { name: string; license: string; notice: string } {
  if (source.ID === 'n5' || source.ID === 'globalvoices' || source.ID === 'own') {
    return {
      name: formatMessage(locale, `reading.source.${source.ID}.name` as MessageKey),
      license: formatMessage(locale, `reading.source.${source.ID}.license` as MessageKey),
      notice: formatMessage(locale, `reading.source.${source.ID}.notice` as MessageKey),
    };
  }
  if (source.ID === 'course') {
    return {
      name: source.Name,
      license: formatMessage(locale, 'reading.source.course.license'),
      notice: formatMessage(locale, 'reading.source.course.notice'),
    };
  }
  return { name: source.Name, license: source.License, notice: source.Notice };
}

export function localizedFeedWarning(warning: string, locale: Locale): string {
  if (warning === '內建短文讀取失敗。') return formatMessage(locale, 'reading.warning.gradedLoad');
  if (warning === '來源暫時無法更新，請稍後重試。') return formatMessage(locale, 'reading.warning.fetchFailed');
  return warning;
}

/** A word's false-friend note in the interface language, falling back to the other one; empty for an ordinary word. */
export function falseFriendNote(word: { FalseFriend?: string; FalseFriendEN?: string } | undefined, locale: Locale): string {
  if (!word) return '';
  return (locale === 'en' ? word.FalseFriendEN || word.FalseFriend : word.FalseFriend || word.FalseFriendEN) ?? '';
}
