import { test } from 'node:test';
import assert from 'node:assert/strict';
import { MAX_SUBTITLE_BYTES, readSubtitles, subtitleTitle } from '../src/lib/subtitles.ts';

const read = (text) => readSubtitles(new TextEncoder().encode(text));
const srt = (...cues) => cues.map((text, i) => `${i + 1}\n00:00:${String(i * 3).padStart(2, '0')},000 --> 00:00:${String(i * 3 + 2).padStart(2, '0')},000\n${text}\n`).join('\n');
const ass = (...events) => `[Script Info]\nTitle: x\n\n[V4+ Styles]\nFormat: Name, Fontname\nStyle: Default,Arial\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n${events.join('\n')}\n`;
const dialogue = (start, end, text, effect = '') => `Dialogue: 0,0:00:${start},0:00:${end},Default,花子,0,0,0,${effect},${text}`;

/** Encodes text by looking every character up in what the decoder makes of each pair of bytes. */
function encode(text, encoding) {
  const decoder = new TextDecoder(encoding);
  const table = new Map();
  for (let lead = 0x81; lead <= 0xfe; lead++) {
    for (let trail = 0x40; trail <= 0xfe; trail++) {
      const char = decoder.decode(Uint8Array.of(lead, trail));
      if (char.length === 1 && !table.has(char)) table.set(char, [lead, trail]);
    }
  }
  return Uint8Array.from([...text].flatMap((char) => (char.charCodeAt(0) < 0x80 ? [char.charCodeAt(0)] : table.get(char))));
}

function utf16(text, littleEndian) {
  const view = new DataView(new ArrayBuffer(text.length * 2));
  [...text].forEach((char, i) => view.setUint16(i * 2, char.charCodeAt(0), littleEndian));
  return new Uint8Array(view.buffer);
}

test('every format gives the same lines', () => {
  const want = { lines: ['今日は　学校へ行きます。', 'そう, ですか。'] };
  assert.deepEqual(read(srt('<i>今日は</i>\n学校へ行きます。', '{\\an8}<font color="#fff">そう, ですか。</font>')), want);
  assert.deepEqual(read(`WEBVTT - x\n\nSTYLE\n::cue { color: red }\n\nNOTE これは消える\n\nintro\n00:01.000 --> 00:02.000 align:start\n<v 花子><c.a>今日は</c>\n学校へ<00:01.500>行きます。</v>\n\n00:00:03.000 --> 00:00:04.000\nそう, ですか。\n`), want);
  // Events stand in the order they were typed.
  assert.deepEqual(read(ass(dialogue('03.00', '04.00', '{\\fad(1,2)}そう, ですか。'), dialogue('01.00', '02.00', '今日は\\N学校へ行きます。'))), want);
});

test('a loosely written SRT file keeps its text', () => {
  const text = '\uFEFF1\r\n0:00:01.000 --> 0:00:02.000\r\n三、\r\n\r\n二、いち！\r\n2\r\n00:00:03,000-->00:00:04,000\r\n行こう。\r\n\r\n3\r\n00:00:05,000 --> 00:00:06,000';
  assert.deepEqual(read(text), { lines: ['三、　二、いち！', '行こう。'] });
});

test('what is not said is left out', () => {
  assert.deepEqual(read(srt(
    '（花子）おはよう。\n（太郎）おう。',
    '（ドアが\n開く音）',
    '♪～',
    '- 行くの？\n- うん。',
    '母：漢字(かんじ)を書いて。',
    '《もう 遅いか…》',
    'ﾃﾚﾋﾞ見る？➡',
    'Really?',
    '了解。',
  )), { lines: ['おはよう。', 'おう。', '行くの？', 'うん。', '漢字を書いて。', 'もう 遅いか…', 'テレビ見る？', '了解。'] });
  assert.deepEqual(read(srt('<ruby>空<rt>そら</rt></ruby>が青い。', 'A&amp;Bを見た。&lrm;')), { lines: ['空が青い。', 'A&Bを見た。'] });
});

test('ASS comments, drawings and animated songs are left out', () => {
  assert.deepEqual(read(ass(
    `Comment: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,メモです。`,
    dialogue('01.00', '02.00', '{\\p1}m 0 0 l 10 0 あ{\\p0}'),
    dialogue('02.00', '03.00', '{\\pos(10,20)}駅です。'),
    dialogue('03.00', '04.00', 'き', 'fx'),
  )), { lines: ['駅です。'] });
});

test('a line written again while it is on the screen counts once', () => {
  const sign = [0, 1, 2, 3].map((i) => dialogue(`01.0${i}`, `01.0${i + 1}`, `{\\pos(${i},0)}入り口です`));
  assert.deepEqual(read(ass(...sign, dialogue('05.00', '06.00', '入り口です'))), { lines: ['入り口です', '入り口です'] });
  const rolling = '1\n00:00:00,000 --> 00:00:02,000\nまず、これ。\n\n2\n00:00:02,000 --> 00:00:04,000\nまず、これ。\n次は、あれ。\n';
  assert.deepEqual(read(rolling), { lines: ['まず、これ。', '次は、あれ。'] });
});

test('a translation beside the Japanese is left out', () => {
  assert.deepEqual(read(srt('今天去学校。\n今日は学校へ行く。', '走吧。\n行こう。', '好。\nいいよ。')), { lines: ['今日は学校へ行く。', '行こう。', 'いいよ。'] });
  assert.deepEqual(read(ass(dialogue('01.00', '02.00', "Let's go.\\N{\\fs20}行こう。"))), { lines: ['行こう。'] });
});

test('Japanese encodings other than UTF-8 are recognized', () => {
  const text = srt('今日は学校へ行きます。', 'テレビを見ました。');
  const want = { lines: ['今日は学校へ行きます。', 'テレビを見ました。'] };
  for (const encoding of ['shift_jis', 'euc-jp']) assert.deepEqual(readSubtitles(encode(text, encoding)), want, encoding);
  for (const littleEndian of [true, false]) {
    assert.deepEqual(readSubtitles(utf16(text, littleEndian)), want);
    assert.deepEqual(readSubtitles(utf16(`\uFEFF${text}`, littleEndian)), want);
  }
  const damaged = new TextEncoder().encode(text);
  assert.equal(readSubtitles(Uint8Array.of(...damaged, 0xff)).lines[0], want.lines[0]);
});

test('a file that cannot be used says why', () => {
  assert.deepEqual(read('今日は学校へ行きます。'), { problem: 'notSubtitles' });
  assert.deepEqual(read(''), { problem: 'notSubtitles' });
  assert.deepEqual(readSubtitles(Uint8Array.from({ length: 3000 }, (_, i) => i * 7)), { problem: 'notSubtitles' });
  assert.deepEqual(read(srt('今天去学校。', 'Hello.')), { problem: 'noJapanese' });
  assert.deepEqual(readSubtitles(new Uint8Array(MAX_SUBTITLE_BYTES + 1)), { problem: 'tooLarge' });
});

test('a text is named after its file', () => {
  assert.equal(subtitleTitle('[Team] 朝の駅 - 03 [1080p].ja.srt'), '朝の駅 - 03');
  assert.equal(subtitleTitle('[03].ass'), '[03]');
  assert.equal(subtitleTitle(`${'あ'.repeat(90)}.vtt`), 'あ'.repeat(80));
});
