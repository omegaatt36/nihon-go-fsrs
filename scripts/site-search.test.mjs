import assert from 'node:assert/strict';
import test from 'node:test';
import { excerpt, find } from '../site/search.js';

const sections = [
  ['Daily plan', 'Daily plan', 'daily-plan/', 'What to do again each day.'],
  ['Configuration', 'AI features', 'configuration/#ai-features', 'GEMINI_API_KEY turns them on.'],
  ['Self-hosting', 'Admin account', 'self-hosting/#admin', 'Set ALLOWED_USER_IDS, then read about AI.'],
  ['匯入課本', '匯入自己的課本', 'courses/#importing', '選一個檔案，app 會列出每一課。'],
  ['疑難排解', '無法取得麥克風', 'troubleshooting/#microphone', '請檢查瀏覽器權限。'],
];
const addresses = query => find(sections, query).map(found => found.address);

test('ranks a heading above the text', () => {
  assert.deepEqual(addresses('ai'), ['configuration/#ai-features', 'self-hosting/#admin']);
});

test('starts Latin words where a word starts', () => {
  assert.deepEqual(addresses('gain'), [], 'not inside "again"');
  assert.deepEqual(addresses('user'), ['self-hosting/#admin'], 'a part of a setting name');
  assert.deepEqual(addresses('gemini_api_key'), ['configuration/#ai-features']);
});

test('needs every word of the query', () => {
  assert.deepEqual(addresses('admin allowed'), ['self-hosting/#admin']);
  assert.deepEqual(addresses('admin gemini'), []);
  assert.deepEqual(addresses('   '), []);
});

test('finds Chinese without spaces, also when the page puts words between', () => {
  assert.deepEqual(addresses('麥克風'), ['troubleshooting/#microphone']);
  assert.deepEqual(addresses('匯入我的課本'), ['courses/#importing']);
  assert.deepEqual(addresses('ＡＩ'), ['configuration/#ai-features', 'self-hosting/#admin'], 'full-width letters');
});

test('cuts out the text around the first match', () => {
  assert.deepEqual(excerpt('Read about AI, and AI again.', 'ai'), [['Read about ', false], ['AI', true], [', and ', false], ['AI', true], [' again.', false]]);
  const long = `${'word '.repeat(60)}needle ${'word '.repeat(60)}`;
  const pieces = excerpt(long, 'needle');
  assert.deepEqual(pieces.find(([, match]) => match), ['needle', true]);
  assert.ok(pieces.map(([text]) => text).join('').length < 140);
  assert.deepEqual([pieces[0][0], pieces.at(-1)[0]], ['… ', ' …']);
  assert.deepEqual(excerpt('Nothing here.', 'needle'), [['Nothing here.', false]]);
});
