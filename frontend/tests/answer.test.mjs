import { test } from 'node:test';
import assert from 'node:assert/strict';
import { answerBody, missOf, retryHref } from '../src/lib/answer.ts';
import { defaultSettings } from '../src/lib/settings.ts';

const word = { Kanji: '遊ぶ', Kana: 'あそぶ', Romaji: 'asobu', Simple: '[自動1]玩耍', English: '', ExampleJP: '遊園地で遊んでいる。', ExampleEN: '在遊樂場玩耍。', Audio: 'a.mp3', Level: 'N5', Pitch: [0] };
const question = { Direction: 'kanji_to_reading', Set: 'n5', Prompt: '遊ぶ', Answer: 'あそぶ', Options: [], Accepted: ['あそぶ'], Word: word, NextHref: '/ui/quiz?kind=vocab' };

test('the answer form names the item and how it was asked, never its answer', () => {
  const body = answerBody('vocab', { ...question, StemOnly: true }, 'あそぶ', true);
  assert.deepEqual(Object.fromEntries(body), { kind: 'vocab', key: '遊ぶ\tあそぶ', picked: 'あそぶ', set: 'n5', input: 'type', direction: 'kanji_to_reading', stem: '1' });
});

test('an in-round retry is flagged so the server grades it without scheduling', () => {
  assert.equal(answerBody('vocab', question, 'あそぶ', false, true).get('retry'), '1');
  assert.equal(answerBody('vocab', question, 'あそぶ', false).has('retry'), false);
});

test('a due-queue question is flagged and a sentence question names its sentence', () => {
  const sentence = { Key: '入れる\tいれる', Prefix: 'ミルク', Answer: 'を', Suffix: 'コーヒーに入れる。', Translation: '往咖啡里加牛奶。', Level: 'N5', KanjiBlank: false };
  const body = answerBody('particle', { ...question, Direction: undefined, Sentence: sentence, FromDueQueue: true }, 'を', false);
  assert.equal(body.get('due'), '1');
  assert.equal(body.get('key'), '入れる\tいれる');
  assert.equal(body.get('prefix'), 'ミルク');
  assert.equal(body.get('input'), 'choice');
});

test('a kana question names its hiragana key and mode', () => {
  const body = answerBody('kana', { ...question, Word: undefined, Hiragana: 'あ', Mode: 'katakana', Direction: 'forward' }, 'ア', false);
  assert.equal(body.get('key'), 'あ');
  assert.equal(body.get('mode'), 'katakana');
});

test('an empty answer is sent as is, which the server records as a miss', () => {
  assert.equal(answerBody('kana', { ...question, Word: undefined }, '', false).get('picked'), '');
});

test('a miss identifies its item by the drill that asked it', () => {
  assert.deepEqual(missOf('kana', { ...question, Hiragana: 'は', Word: undefined }), { kind: 'kana', key: 'は', direction: 'kanji_to_reading' });
  assert.deepEqual(missOf('vocab', question), { kind: 'vocab', key: '遊ぶ\tあそぶ', direction: 'kanji_to_reading' });
  assert.deepEqual(missOf('verb', { ...question, Direction: undefined, Form: 'te' }).direction, 'te');
  assert.deepEqual(missOf('adjective', { ...question, Direction: undefined, Form: 'past' }), { kind: 'adjective', key: '遊ぶ\tあそぶ', direction: 'past' });
  const fill = missOf('cloze', { ...question, Direction: undefined, Sentence: { Key: 'k' } });
  assert.deepEqual(fill, { kind: 'cloze', key: 'k', direction: 'fill' });
  const sentence = missOf('sentence', { ...question, Direction: 'zh_ja', Word: undefined, ItemKey: '私は学生です。' });
  assert.deepEqual(sentence, { kind: 'sentence', key: '私は学生です。', direction: 'zh_ja' });
  const body = answerBody('sentence', { ...question, Direction: 'zh_ja', Word: undefined, ItemKey: '私は学生です。' }, '私は学生です。', false);
  assert.equal(body.get('key'), '私は学生です。');
  assert.equal(body.get('kind'), 'sentence');
});

test('retry URLs ask for exactly the missed item', () => {
  const url = (miss) => new URL(retryHref(miss, defaultSettings), 'http://x').searchParams;
  const kana = url({ kind: 'kana', key: 'は', direction: 'reverse' });
  assert.equal(kana.get('focus'), 'は');
  assert.equal(kana.get('direction'), 'reverse');
  assert.equal(kana.get('mode'), 'hiragana');
  assert.equal(url({ kind: 'verb', key: 'k', direction: 'te' }).get('form'), 'te');
  assert.equal(url({ kind: 'adjective', key: 'k', direction: 'adverb' }).get('form'), 'adverb');
  assert.equal(url({ kind: 'vocab', key: 'k', direction: 'listening' }).get('direction'), 'listening');
  assert.equal(url({ kind: 'cloze', key: 'k', direction: 'fill' }).get('set'), 'all');
});

test('retry URLs keep the typed mode where the server grades it', () => {
  const typed = structuredClone(defaultSettings);
  typed.kana.input = 'type';
  typed.vocab.input = 'type';
  typed.cloze.input = 'type';
  const url = (miss) => new URL(retryHref(miss, typed), 'http://x').searchParams;
  assert.equal(url({ kind: 'kana', key: 'は', direction: 'reverse' }).get('input'), 'type');
  assert.equal(url({ kind: 'kana', key: 'は', direction: 'katakana:writing' }).has('input'), false);
  assert.equal(url({ kind: 'vocab', key: 'k', direction: 'kanji_to_reading' }).get('input'), 'type');
  assert.equal(url({ kind: 'vocab', key: 'k', direction: 'listening' }).has('input'), false);
  assert.equal(url({ kind: 'cloze', key: 'k', direction: 'fill' }).get('input'), 'type');
});

test('a kana retry preserves the script of the actual question in a mixed round', () => {
  const miss = missOf('kana', { ...question, Hiragana: 'は', Mode: 'katakana', Direction: 'reverse', Word: undefined });
  assert.equal(miss.direction, 'katakana:reverse');
  const url = new URL(retryHref(miss, defaultSettings), 'http://x').searchParams;
  assert.equal(url.get('mode'), 'katakana');
  assert.equal(url.get('direction'), 'reverse');
});

test('a supplied submission ID is reused in the answer request', () => {
  assert.equal(answerBody('vocab', question, 'あそぶ', true, false, 'submission-1').get('request_id'), 'submission-1');
  assert.equal(answerBody('vocab', question, 'あそぶ', true, false, 'submission-1').get('request_id'), 'submission-1');
});

test('a counters question names its item and group, and a miss retries it', () => {
  const counter = { Group: 'time', ItemKey: '4時', Prompt: '4時', Answer: 'よじ', Options: [], Meaning: '點（時刻）', NextHref: '/ui/quiz?kind=counter&group=time' };
  const body = answerBody('counter', counter, 'よんじ', false);
  assert.equal(body.get('key'), '4時');
  assert.equal(body.get('group'), 'time');
  const miss = missOf('counter', counter);
  assert.deepEqual(miss, { kind: 'counter', key: '4時', direction: 'read' });
  const url = new URL(retryHref(miss, defaultSettings), 'http://x').searchParams;
  assert.equal(url.get('kind'), 'counter');
  assert.equal(url.get('focus'), '4時');
});

test("an on'yomi question names its rule and its kanji, and a miss retries the rule", () => {
  const onyomi = { Direction: 'guess', ItemKey: 'k', Prompt: '国', Answer: 'コク', Options: [], Onyomi: { Zhuyin: 'ㄍㄨㄛˊ', Pinyin: 'guó', Taiwanese: 'kok', Untaught: false }, NextHref: '/ui/quiz?kind=onyomi' };
  const body = answerBody('onyomi', onyomi, 'コツ', false);
  assert.equal(body.get('key'), 'k');
  assert.equal(body.get('char'), '国');
  const miss = missOf('onyomi', onyomi);
  assert.deepEqual(miss, { kind: 'onyomi', key: 'k', direction: 'guess' });
  assert.equal(new URL(retryHref(miss, defaultSettings), 'http://x').searchParams.get('focus'), 'k');
});

test('a kanji question names its character and direction, and a miss retries it the same way', () => {
  const kanji = { Direction: 'write', Set: 'n5', ItemKey: '山', Prompt: 'サン・やま', Answer: '山', Options: [], NextHref: '/ui/quiz?kind=kanji&direction=write&set=n5' };
  const body = answerBody('kanji', kanji, '山', false);
  assert.equal(body.get('key'), '山');
  assert.equal(body.get('direction'), 'write');
  assert.equal(body.get('set'), 'n5');
  assert.equal(body.get('expected'), null);
  const kanjiRead = { Direction: 'read', Set: 'n5', ItemKey: '日', Prompt: '日', Answer: 'ひ', Options: ['ひ', 'か'], NextHref: '/ui/quiz?kind=kanji&direction=read&set=n5' };
  assert.equal(answerBody('kanji', kanjiRead, 'か', false).get('expected'), 'ひ');
  assert.equal(answerBody('kanji', { ...kanji, Direction: 'pick' }, '山', false).get('expected'), null);
  const miss = missOf('kanji', kanji);
  assert.deepEqual(miss, { kind: 'kanji', key: '山', direction: 'write' });
  const url = new URL(retryHref(miss, defaultSettings), 'http://x').searchParams;
  assert.equal(url.get('kind'), 'kanji');
  assert.equal(url.get('direction'), 'write');
  assert.equal(url.get('focus'), '山');
});

test('a missed sentence is asked again the way it was asked', () => {
  const played = { ...question, Direction: 'listening', Word: undefined, ItemKey: 'ねこです。', Speech: 'ねこです。' };
  const url = new URL(retryHref(missOf('sentence', played), defaultSettings), 'http://x').searchParams;
  assert.deepEqual([url.get('kind'), url.get('focus'), url.get('direction')], ['sentence', 'ねこです。', 'listening']);
});

test('a missed word of a course or an app\'s own drill is played again when it was played', () => {
  const direction = (miss) => new URL(retryHref(miss, defaultSettings), 'http://x').searchParams.get('direction');
  assert.equal(direction({ kind: 'lesson_word', key: 'teacher', direction: 'listening' }), 'listening');
  assert.equal(direction({ kind: 'capital', key: 'fr', direction: 'listening' }), 'listening');
  assert.equal(direction({ kind: 'capital', key: 'fr', direction: 'pick' }), null);
});

test('a grammar question names its point and the sentence around the blank', () => {
  const grammar = { ItemKey: 'sample-02-kore', Lesson: 2, Title: 'これ／それ／あれ', Prompt: '（　）は机です。', Answer: 'これ', Options: [], NextHref: '/ui/quiz?kind=grammar', Sentence: { Key: 'sample-02-kore', Prefix: '', Answer: 'これ', Suffix: 'は机です。', Translation: '這是桌子。', Level: '' } };
  const body = answerBody('grammar', grammar, 'それ', false);
  assert.equal(body.get('key'), 'sample-02-kore');
  assert.equal(body.get('prefix'), '');
  assert.equal(body.get('suffix'), 'は机です。');
  assert.deepEqual(missOf('grammar', grammar), { kind: 'grammar', key: 'sample-02-kore', direction: 'fill' });
  assert.equal(body.get('zh'), '這是桌子。');
  assert.equal(answerBody('cloze', { ...grammar, ItemKey: undefined }, 'これ', false).get('suffix'), null);
  assert.equal(answerBody('cloze', { ...grammar, ItemKey: undefined }, 'これ', false).get('zh'), null);
});

test('a lesson fill-in names its word and the sentence around the blank', () => {
  const cloze = { Direction: 'fill', ItemKey: 'send', Lesson: 2, Prompt: '他昨天寄了信。', Answer: 'sent', Speech: 'send', Options: ['sent', 'went'], NextHref: '/ui/quiz?kind=lesson_cloze', Sentence: { Prefix: 'He ', Answer: 'sent', Suffix: ' the letter yesterday.', Translation: '他昨天寄了信。' } };
  const body = answerBody('lesson_cloze', cloze, 'went', false);
  assert.equal(body.get('key'), 'send');
  assert.equal(body.get('prefix'), 'He ');
  assert.equal(body.get('suffix'), ' the letter yesterday.');
  assert.equal(body.get('zh'), null);
  const miss = missOf('lesson_cloze', cloze);
  assert.deepEqual(miss, { kind: 'lesson_cloze', key: 'send', direction: 'fill' });
  const url = new URL(retryHref(miss, defaultSettings), 'http://x').searchParams;
  assert.equal(url.get('kind'), 'lesson_cloze');
  assert.equal(url.get('focus'), 'send');
});

test('a word-order answer sends the arranged sentence under the sentence key', () => {
  const order = { Direction: 'arrange', ItemKey: '私は映画を見ます。', Lesson: 6, Prompt: '我看電影。', Answer: '私は映画を見ます。', Options: ['見ます。', '私は', '映画を'], NextHref: '/ui/quiz?kind=order' };
  const body = answerBody('order', order, '私は映画を見ます。', false);
  assert.equal(body.get('kind'), 'order');
  assert.equal(body.get('key'), '私は映画を見ます。');
  assert.equal(body.get('direction'), 'arrange');
  const miss = missOf('order', order);
  assert.deepEqual(miss, { kind: 'order', key: '私は映画を見ます。', direction: 'arrange' });
  const url = new URL(retryHref(miss, defaultSettings), 'http://x').searchParams;
  assert.equal(url.get('kind'), 'order');
  assert.equal(url.get('focus'), '私は映画を見ます。');
});
