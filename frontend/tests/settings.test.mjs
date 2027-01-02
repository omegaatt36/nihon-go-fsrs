import { test } from 'node:test';
import assert from 'node:assert/strict';
import { KINDS, canType, isListening, planHref, courseGrammarHref, courseHref, courseLessonWordHref, courseOrderHref, courseSentenceHref, defaultSettings, isFixedRoundHref, lessonCheckHref, mistakesHref, loadPrefs, loadSettings, normalizeSettings, optionsOf, quizHref, reviewHref, withoutListening, wordPathHref } from '../src/lib/settings.ts';

function withStorage(entries, run) {
  const original = globalThis.localStorage;
  globalThis.localStorage = { getItem: (key) => entries[key] ?? null, setItem() {} };
  try { return run(); } finally { globalThis.localStorage = original; }
}

test('quiz URLs carry each drill its own parameters', () => {
  assert.equal(quizHref(defaultSettings, 'kana'), '/ui/quiz?kind=kana&mode=hiragana&direction=forward&set=seion&input=choice');
  assert.equal(quizHref({ ...defaultSettings, kana: { ...defaultSettings.kana, direction: 'writing', input: 'type' } }, 'kana'), '/ui/quiz?kind=kana&mode=hiragana&direction=writing&set=seion');
  assert.equal(quizHref(defaultSettings, 'verb'), '/ui/quiz?kind=verb&form=masu&set=n5');
  assert.equal(quizHref(defaultSettings, 'adjective'), '/ui/quiz?kind=adjective&form=negative&set=n5');
  assert.equal(quizHref(defaultSettings, 'particle'), '/ui/quiz?kind=particle&set=n5');
});

test('both listening directions wait for the clip before an answer', () => {
  assert.equal(isListening('listening'), true);
  assert.equal(isListening('listening_to_word'), true);
  assert.equal(isListening('kanji_to_reading'), false);
  assert.equal(isListening(undefined), false);
});

test('typing is only requested where the server grades it', () => {
  assert.equal(canType('kana'), true);
  assert.equal(canType('kana', 'listening'), true);
  assert.equal(canType('kana', 'writing'), false);
  assert.equal(canType('cloze'), true);
  assert.equal(canType('verb'), false);
  assert.equal(canType('vocab', 'kanji_to_reading'), true);
  assert.equal(canType('vocab', 'reading_to_meaning'), false);
  assert.equal(canType('vocab', 'listening'), false);
  assert.equal(canType('vocab', 'by_shape'), true);
  assert.equal(canType('vocab', 'listening_to_word'), false);
  assert.match(quizHref({ ...defaultSettings, vocab: { direction: 'by_shape', set: 'n5', input: 'type' } }, 'vocab'), /direction=by_shape.*input=type/);
  const settings = structuredClone(defaultSettings);
  settings.vocab.direction = 'listening';
  settings.vocab.input = 'type';
  assert.equal(new URL(quizHref(settings, 'vocab'), 'http://x').searchParams.has('input'), false);
});

test('label groups come back in teaching order, not the alphabetical order Go serialises', () => {
  const labels = { vset: { all: '全部', n1: 'N1', n2: 'N2', n3: 'N3', n4: 'N4', n5: 'N5' }, set: { all: '全部', dakuon: '濁音', gaikoku: '外來音', seion: '清音', yoon: '拗音' } };
  assert.deepEqual(optionsOf(labels, 'vset').map(([key]) => key), ['n5', 'n4', 'n3', 'n2', 'n1', 'all']);
  assert.deepEqual(optionsOf(labels, 'set').map(([key]) => key), ['seion', 'dakuon', 'yoon', 'gaikoku', 'all']);
  assert.deepEqual(optionsOf(labels, 'missing'), []);
});

test('stored settings are merged over defaults and mistyped entries are ignored', () => {
  withStorage({ nihongo_settings_v2: JSON.stringify({ kana: { mode: 'katakana', set: 42 }, vocab: 'oops' }) }, () => {
    const settings = loadSettings();
    assert.equal(settings.kana.mode, 'katakana');
    assert.equal(settings.kana.set, defaultSettings.kana.set);
    assert.deepEqual(settings.vocab, defaultSettings.vocab);
  });
  withStorage({ nihongo_settings_v2: '{not json' }, () => assert.deepEqual(loadSettings(), defaultSettings));
});

test('an unknown round length falls back to the default', () => {
  withStorage({ nihongo_prefs_v2: JSON.stringify({ sessionLength: 7, autoNext: false }) }, () => {
    const prefs = loadPrefs();
    assert.equal(prefs.sessionLength, 10);
    assert.equal(prefs.autoNext, false);
  });
  withStorage({ nihongo_prefs_v2: JSON.stringify({ sessionLength: 0 }) }, () => assert.equal(loadPrefs().sessionLength, 0));
});

test('new learners advance manually unless they explicitly enable automatic advancement', () => {
  withStorage({}, () => assert.equal(loadPrefs().autoNext, false));
  withStorage({ nihongo_prefs_v2: JSON.stringify({ autoNext: true }) }, () => assert.equal(loadPrefs().autoNext, true));
});

test('review leaves out only the drills the learner turned off', () => {
  withStorage({}, () => assert.deepEqual(loadPrefs().reviewOff, []));
  withStorage({ nihongo_prefs_v2: JSON.stringify({ reviewOff: ['kanji', 7, 'kanji', 'flags'] }) }, () => {
    assert.deepEqual(loadPrefs().reviewOff, ['kanji', 'flags']);
  });
  withStorage({ nihongo_prefs_v2: JSON.stringify({ reviewOff: 'kana' }) }, () => assert.deepEqual(loadPrefs().reviewOff, []));
});

test('a list of drills to review, as older versions saved it, becomes the drills left out', () => {
  const off = (reviewKinds) => withStorage({ nihongo_prefs_v2: JSON.stringify({ reviewKinds }) }, () => loadPrefs().reviewOff);
  assert.deepEqual(off(['verb', 'bogus', 'vocab', 'vocab']), ['kana', 'adjective', 'particle', 'cloze', 'sentence', 'grammar', 'order', 'counter', 'kanji', 'onyomi', 'lesson_word', 'lesson_cloze']);
  assert.deepEqual(off([]), KINDS);
  assert.deepEqual(off('kana'), []);
  assert.deepEqual(off(['kana', 'vocab', 'verb', 'particle', 'cloze']), [], 'every drill of the version before the adjective drill');
});

test('the review URL names the offered drills only when some are left out', () => {
  assert.equal(reviewHref(['kana', 'vocab', 'verb'], []), '/ui/quiz?kind=due');
  assert.equal(reviewHref(['kana', 'vocab', 'verb'], ['lesson_word']), '/ui/quiz?kind=due', 'a drill this server lacks changes nothing');
  assert.equal(reviewHref(['kana', 'vocab', 'verb'], ['kana']), '/ui/quiz?kind=due&only=vocab&only=verb');
});

test('courseGrammarHref drills a textbook scope\'s grammar points', () => {
  assert.equal(courseGrammarHref(3, 2), '/ui/quiz?kind=grammar&course=3&lesson=2');
  assert.equal(courseGrammarHref(3, 2, true), '/ui/quiz?kind=grammar&course=3&lesson=2&scope=only');
  assert.equal(quizHref(normalizeSettings({}), 'grammar'), '/ui/quiz?kind=grammar');
});

test('planHref asks the plan\'s questions only', () => {
  assert.equal(planHref(courseGrammarHref(3, 2, true)), '/ui/quiz?kind=grammar&course=3&lesson=2&scope=only&plan=1');
  assert.equal(withoutListening(planHref(courseSentenceHref(defaultSettings, 3, 2, true))), '/ui/quiz?kind=sentence&course=3&lesson=2&scope=only&plan=1');
});

test('courseOrderHref drills a textbook scope\'s word-order sentences', () => {
  assert.equal(courseOrderHref(3, 2), '/ui/quiz?kind=order&course=3&lesson=2');
  assert.equal(courseOrderHref(3, 2, true), '/ui/quiz?kind=order&course=3&lesson=2&scope=only');
  assert.equal(quizHref(normalizeSettings({}), 'order'), '/ui/quiz?kind=order');
});

test('courseLessonWordHref drills a textbook scope\'s own words', () => {
  assert.equal(courseLessonWordHref(defaultSettings, 3, 2), '/ui/quiz?kind=lesson_word&direction=mixed&course=3&lesson=2');
  const quiet = normalizeSettings({ lesson_word: { direction: 'meaning_to_word' } });
  assert.equal(courseLessonWordHref(quiet, 3, 2, true), '/ui/quiz?kind=lesson_word&direction=meaning_to_word&course=3&lesson=2&scope=only');
  assert.equal(quizHref(normalizeSettings({}), 'lesson_word'), '/ui/quiz?kind=lesson_word&direction=mixed');
});

test('a drill the study app brought keeps its own settings, and starts with listening on', () => {
  const settings = normalizeSettings({ app_drills: { capital: { direction: 'pick', input: 'type' }, snack: { input: 3 } } });
  assert.deepEqual(settings.app_drills, { capital: { direction: 'pick', input: 'type' }, snack: { direction: 'mixed', input: 'choice' } });
  assert.equal(quizHref(settings, 'capital'), '/ui/quiz?kind=capital&direction=pick', 'the question itself says it can be typed');
  assert.equal(quizHref(settings, 'never_set'), '/ui/quiz?kind=never_set&direction=mixed');
  assert.deepEqual(normalizeSettings({ app_drills: null }).app_drills, {});
});

test('withoutListening only changes a round that mixes listening in', () => {
  assert.equal(withoutListening('/ui/quiz?kind=lesson_word&direction=mixed&course=3'), '/ui/quiz?kind=lesson_word&course=3');
  assert.equal(withoutListening('/ui/quiz?kind=vocab&direction=listening'), '/ui/quiz?kind=vocab&direction=listening');
});

test('courseSentenceHref drills a textbook scope\'s example sentences', () => {
  assert.equal(courseSentenceHref(defaultSettings, 3, 2), '/ui/quiz?kind=sentence&direction=mixed&course=3&lesson=2');
  assert.equal(courseSentenceHref(normalizeSettings({ sentence: { direction: 'zh_ja' } }), 3, 2, true), '/ui/quiz?kind=sentence&direction=zh_ja&course=3&lesson=2&scope=only');
  assert.equal(quizHref(normalizeSettings({ sentence: {} }), 'sentence'), '/ui/quiz?kind=sentence&direction=mixed');
});

test('wordPathHref drills one level with the saved direction and leaves the settings alone', () => {
  const settings = normalizeSettings({ vocab: { direction: 'reading_to_meaning', set: 'n2', input: 'choice' } });
  assert.equal(wordPathHref(settings, 'n4'), '/ui/quiz?kind=vocab&direction=reading_to_meaning&set=n4');
});

test('courseHref drills a textbook scope with the saved direction', () => {
  const settings = normalizeSettings({ vocab: { direction: 'reading_to_meaning', set: 'n2', input: 'choice' } });
  assert.equal(courseHref(settings, 3, 2), '/ui/quiz?kind=vocab&direction=reading_to_meaning&set=all&course=3&lesson=2');
  assert.equal(courseHref(settings, 3, 2, true), '/ui/quiz?kind=vocab&direction=reading_to_meaning&set=all&course=3&lesson=2&scope=only');
  assert.equal(settings.vocab.set, 'n2');
});

test('the home focus is kept as a string and defaults to none', () => {
  withStorage({}, () => assert.equal(loadPrefs().focus, ''));
  withStorage({ nihongo_prefs_v2: JSON.stringify({ focus: 'course:3' }) }, () => assert.equal(loadPrefs().focus, 'course:3'));
  withStorage({ nihongo_prefs_v2: JSON.stringify({ focus: 5 }) }, () => assert.equal(loadPrefs().focus, ''));
});

test('the kanji drill keeps its direction and level in the quiz URL', () => {
  assert.equal(quizHref(normalizeSettings({}), 'kanji'), '/ui/quiz?kind=kanji&direction=read&set=n5');
  assert.equal(quizHref(normalizeSettings({ kanji: { direction: 'write', set: 'all' } }), 'kanji'), '/ui/quiz?kind=kanji&direction=write&set=all');
});

test('the counters drill keeps its group in the quiz URL', () => {
  const settings = normalizeSettings({ counter: { group: 'time' } });
  assert.equal(quizHref(settings, 'counter'), '/ui/quiz?kind=counter&group=time');
  assert.equal(quizHref(normalizeSettings({}), 'counter'), '/ui/quiz?kind=counter&group=all');
});

test('locale preference defaults to auto and ignores unknown tags', () => {
  withStorage({}, () => assert.equal(loadPrefs().locale, ''));
  withStorage({ nihongo_prefs_v2: JSON.stringify({ locale: 'en' }) }, () => assert.equal(loadPrefs().locale, 'en'));
  withStorage({ nihongo_prefs_v2: JSON.stringify({ locale: 'zh-TW' }) }, () => assert.equal(loadPrefs().locale, 'zh-TW'));
  withStorage({ nihongo_prefs_v2: JSON.stringify({ locale: 'fr' }) }, () => assert.equal(loadPrefs().locale, ''));
});

test('a lesson check and a notebook round are their own rounds, recognised by their kind', () => {
  assert.equal(lessonCheckHref(3, 2), '/ui/quiz?kind=checkpoint&course=3&lesson=2');
  assert.equal(isFixedRoundHref(lessonCheckHref(3, 2)), true);
  assert.equal(isFixedRoundHref(`${mistakesHref()}&since=1766044800`), true);
  assert.equal(isFixedRoundHref('/ui/quiz?kind=vocab&course=3&lesson=2'), false);
});
