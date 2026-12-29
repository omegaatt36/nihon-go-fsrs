import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  CATALOGS,
  detectLocale,
  formatMessage,
  falseFriendNote,
  htmlLang,
  languageName,
  localizedAdjClass,
  localizedCounterMeaning,
  localizedKanjiMeaning,
  kanjiPromptMeaning,
  localizedFeedWarning,
  localizedLabels,
  localizedReadingSource,
  localizedReviewLabel,
  localizedTrackShort,
  localizedWeekday,
  localizedWordGloss,
  normalizeLocalePref,
} from '../src/lib/i18n.ts';
import { optionsOf } from '../src/lib/settings.ts';

const enRaw = JSON.parse(readFileSync(new URL('../src/lib/locales/en.json', import.meta.url), 'utf8'));
const zhRaw = JSON.parse(readFileSync(new URL('../src/lib/locales/zh-TW.json', import.meta.url), 'utf8'));

function placeholders(template) {
  return [...template.matchAll(/\{([a-zA-Z0-9_]+)\}/g)].map((m) => m[1]).sort();
}

test('en and zh-TW locale catalogs have identical sorted keys and matching placeholders', () => {
  const enKeys = Object.keys(enRaw);
  const zhKeys = Object.keys(zhRaw);
  assert.deepEqual(enKeys, [...enKeys].sort(), 'en.json keys must be sorted alphabetically');
  assert.deepEqual(zhKeys, [...zhKeys].sort(), 'zh-TW.json keys must be sorted alphabetically');
  assert.deepEqual(enKeys, zhKeys, 'en.json and zh-TW.json must share the exact same key set');

  for (const key of enKeys) {
    assert.equal(typeof enRaw[key], 'string');
    assert.equal(typeof zhRaw[key], 'string');
    assert.ok(enRaw[key].length > 0, `empty en value for ${key}`);
    assert.ok(zhRaw[key].length > 0, `empty zh-TW value for ${key}`);
    assert.deepEqual(
      placeholders(zhRaw[key]),
      placeholders(enRaw[key]),
      `placeholder mismatch on key ${key}`,
    );
  }
  assert.equal(Object.keys(CATALOGS.en).length, enKeys.length);
  assert.equal(Object.keys(CATALOGS['zh-TW']).length, zhKeys.length);
});

test('detectLocale respects explicit pref, Telegram language_code, and browser languages', () => {
  assert.equal(detectLocale('zh-TW', 'en', ['en-US']), 'zh-TW');
  assert.equal(detectLocale('en', 'zh-hant', ['zh-TW']), 'en');
  assert.equal(detectLocale('', 'zh-hant', ['en-US']), 'zh-TW');
  assert.equal(detectLocale('', 'zh', ['en-US']), 'zh-TW');
  assert.equal(detectLocale('', 'en', ['zh-TW']), 'en');
  assert.equal(detectLocale('', '', ['zh-Hant-TW']), 'zh-TW');
  assert.equal(detectLocale('', '', ['zh-HK']), 'zh-TW');
  assert.equal(detectLocale('', '', ['zh-CN']), 'zh-TW');
  assert.equal(detectLocale('', '', ['en-US']), 'en');
  assert.equal(detectLocale('', '', ['ja', 'en']), 'en');
  assert.equal(detectLocale('', '', []), 'en');
  assert.equal(normalizeLocalePref('fr'), '');
  assert.equal(htmlLang('en'), 'en');
  assert.equal(htmlLang('zh-TW'), 'zh-Hant');
});

test('formatMessage interpolates placeholders and leaves unknown placeholders intact', () => {
  assert.equal(formatMessage('en', 'home.streak', { days: 3 }), '3 / 7 days this week');
  assert.equal(formatMessage('zh-TW', 'home.streak', { days: 3 }), '本週 3 / 7 天');
  assert.equal(formatMessage('en', 'home.streak', { count: 3 }), '{days} / 7 days this week');
  assert.equal(formatMessage('en', 'browse.summary', { total: 100, page: 2, totalPages: 5 }), '100 words · Page 2 / 5');
});

test('wording names the study language and the app', () => {
  assert.equal(languageName('ja', 'zh-TW'), '日文');
  assert.equal(languageName('en', 'zh-TW'), '英文');
  assert.equal(languageName('ja', 'en'), 'Japanese');
  assert.equal(formatMessage('zh-TW', 'app.title', { app: 'english-fsrs', language: '英文' }), 'english-fsrs 英文練習');
});

test('localizedLabels preserves teaching order with optionsOf in both locales', () => {
  const labelsEN = localizedLabels('en');
  const labelsZH = localizedLabels('zh-TW');
  assert.deepEqual(optionsOf(labelsEN, 'vset').map(([k]) => k), ['n5', 'n4', 'n3', 'n2', 'n1', 'all']);
  assert.equal(labelsEN.vset.all, 'All levels');
  assert.equal(labelsZH.vset.all, '全級');
  assert.deepEqual(optionsOf(labelsEN, 'set').map(([k]) => k), ['seion', 'dakuon', 'yoon', 'gaikoku', 'all']);
  assert.equal(labelsEN.ui.vocab, 'Vocabulary');
  assert.equal(labelsZH.ui.vocab, '單字');
});

test('localized helper functions adapt tracks, weekdays, review labels, adjectives, counters, and reading sources', () => {
  assert.equal(localizedWeekday('2026-12-14', 'en'), 'Mon');
  assert.equal(localizedWeekday('2026-12-14', 'zh-TW'), '一');
  assert.equal(localizedWeekday('bad', 'en', 'X'), 'X');

  assert.equal(localizedTrackShort({ ID: 'course:1', Short: '我的課本', Title: 'Book' }, 'en'), 'My Textbook');
  assert.equal(localizedTrackShort({ ID: 'course:2', Short: '第 2 冊', Title: 'Book 2' }, 'en'), 'Book 2');
  assert.equal(localizedTrackShort({ ID: 'course:2', Short: '第 2 冊', Title: 'Book 2' }, 'zh-TW'), '第 2 冊');

  assert.equal(localizedReviewLabel('第 3 課：ここ／そこ', 'en'), 'Lesson 3: ここ／そこ');
  assert.equal(localizedReviewLabel('第 3 課：ここ／そこ', 'zh-TW'), '第 3 課：ここ／そこ');

  assert.equal(localizedAdjClass('na', 'な形容詞', 'en'), 'な-adjective');
  assert.equal(localizedAdjClass('i', 'い形容詞', 'zh-TW'), 'い形容詞');

  assert.equal(localizedCounterMeaning('本', '枝、瓶：細長的東西', 'en'), 'long cylindrical objects (pens, bottles, etc.)');
  assert.equal(localizedCounterMeaning('', '數字', 'en'), 'number');

  assert.equal(localizedKanjiMeaning({ Meaning: '山', MeaningEN: 'mountain' }, 'en'), 'mountain');
  assert.equal(localizedKanjiMeaning({ Meaning: '山', MeaningEN: 'mountain' }, 'zh-TW'), '山');
  assert.equal(localizedKanjiMeaning({ Meaning: '', MeaningEN: 'gloom' }, 'zh-TW'), 'gloom');
  assert.equal(localizedKanjiMeaning(undefined, 'en'), '');

  assert.equal(kanjiPromptMeaning({ Char: '山', Meaning: '山', MeaningEN: 'mountain' }, 'zh-TW'), 'mountain');
  assert.equal(kanjiPromptMeaning({ Char: '日', Meaning: '日；太陽', MeaningEN: 'day; sun' }, 'zh-TW'), '太陽');
  assert.equal(kanjiPromptMeaning({ Char: '木', Meaning: '樹；木頭', MeaningEN: 'tree; wood' }, 'zh-TW'), '樹');
  assert.equal(kanjiPromptMeaning({ Char: '日', Meaning: '日；太陽', MeaningEN: 'day; sun' }, 'en'), 'day; sun');
  assert.equal(kanjiPromptMeaning({ Char: '日', Meaning: '日；太陽', MeaningEN: '日, sun' }, 'en'), 'sun');
  assert.equal(kanjiPromptMeaning(undefined, 'en'), '');

  const n5EN = localizedReadingSource({ ID: 'n5', Name: 'N5 分級短文', URL: '', License: 'orig', Notice: 'zh', AutoRuby: false, Graded: true }, 'en');
  assert.equal(n5EN.name, 'N5 Graded Passages');
  const custom = localizedReadingSource({ ID: 'custom', Name: 'My Feed', URL: '', License: 'CC BY', Notice: 'Custom notice', AutoRuby: true, Graded: false }, 'en');
  assert.equal(custom.name, 'My Feed');

  assert.equal(localizedFeedWarning('來源暫時無法更新，請稍後重試。', 'en'), 'Feed temporarily unavailable; please try again later.');
});

test('localizedWordGloss shows the English gloss in English and keeps Simple otherwise', () => {
  const money = { Simple: '[名]錢', SimpleEN: '[n] money' };
  assert.equal(localizedWordGloss(money, 'en'), '[n] money');
  assert.equal(localizedWordGloss(money, 'zh-TW'), '[名]錢');
  assert.equal(localizedWordGloss({ Simple: '[n] mountain' }, 'en'), '[n] mountain');
  assert.equal(localizedWordGloss({ Simple: '[名]山', SimpleEN: '' }, 'en'), '[名]山');
});

test('a false-friend note follows the interface language and falls back to the other', () => {
  const word = { FalseFriend: '中文', FalseFriendEN: 'English' };
  assert.equal(falseFriendNote(word, 'en'), 'English');
  assert.equal(falseFriendNote(word, 'zh-TW'), '中文');
  assert.equal(falseFriendNote({ FalseFriend: 'pack' }, 'en'), 'pack');
  assert.equal(falseFriendNote({}, 'zh-TW'), '');
  assert.equal(falseFriendNote(undefined, 'en'), '');
});
