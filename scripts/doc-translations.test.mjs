import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import test from 'node:test';
import { changed, groups, pairHeadings, sections } from './doc-translations.mjs';
import { parse } from './markdown.mjs';

const page = '# Page\n\nIntro text\nin two lines.\n\n## One\n\nFirst.\n\n## Two\n\n```sh\nrun\n```';

test('names only the sections that changed', () => {
  const matched = sections(page);
  assert.deepEqual(changed(page, matched), []);
  assert.deepEqual(changed(page.replace('text\nin two', 'text in\ntwo'), matched), [], 'rewrapping is no change');
  assert.deepEqual(changed(page.replace('First', 'Second'), matched), ['one']);
  assert.deepEqual(changed(page.replace('run', 'run --now'), matched), ['two']);
  assert.deepEqual(changed(page.replace('## One', '## Uno'), matched), ['uno', 'one']);
  assert.deepEqual(changed(page, undefined), ['page', 'one', 'two'], 'a page never matched is all new');
});

test('pairs headings and refuses a different outline', () => {
  const english = parse(page);
  assert.deepEqual([...pairHeadings(english, parse('# 頁\n\n## 一\n\n## 二'), 'page')], [['頁', 'page'], ['一', 'one'], ['二', 'two']]);
  assert.throws(() => pairHeadings(english, parse('# 頁\n\n## 一'), 'page'), /should translate "Two", found nothing/);
  assert.throws(() => pairHeadings(english, parse('# 頁\n\n## 一\n\n### 二'), 'page'), /should translate "Two"/);
  assert.throws(() => pairHeadings(english, parse('# 頁\n\n## 一\n\n## 二\n\n## 三'), 'page'), /"三" is not in the English page/);
});

const read = path => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8');

test('docs/README.md groups the pages as the website does', () => {
  const strings = JSON.parse(read('site/locales/en.json'));
  const index = read('docs/README.md').split(/^## /m).slice(1).map(part => [part.split('\n')[0], [...part.matchAll(/^- \[[^\]]+\]\(([\w-]+)\.md\)/gm)].map(match => match[1])]);
  assert.deepEqual(index.slice(0, Object.keys(groups).length), Object.entries(groups).map(([group, names]) => [strings[`docs.group.${group}`], names]));
});

test('the first-day page names buttons and headings the app has', () => {
  for (const [language, page, say] of [['en', 'docs/first-day.md', 'You should see'], ['zh-TW', 'docs/zh-TW/first-day.md', '你應該看到']]) {
    const plain = text => text.replaceAll('’', "'").replace(/\s+/g, ' ');
    const labels = Object.values(JSON.parse(read(`frontend/src/lib/locales/${language}.json`)))
      .filter(label => /\p{L}/u.test(label.replace(/\{\w+\}/g, '')))
      .map(label => new RegExp(`^${plain(label).replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\w+\}/g, '.+')}$`));
    const bold = [...read(page).matchAll(/\*\*([^*]+)\*\*/g)].map(match => plain(match[1])).filter(text => text !== say);
    assert.ok(bold.length);
    for (const text of bold) assert.ok(labels.some(label => label.test(text)), `${page}: the app shows no "${text}"`);
  }
});

test('the troubleshooting page quotes the messages people see', () => {
  const shown = {
    'no-session-cookie-was-received': 'error.auth.cookie',
    'invalid-or-expired-sign-in-code': 'error.auth.otp',
    'too-many-requests': 'error.rateLimit',
    'unknown-device': 'devices.unknown',
    'this-browser-cannot-show-notifications': 'reminder.push.unsupported',
    'notifications-are-blocked': 'reminder.push.denied',
    'no-recording-for-this-line-and-no-voice-on-this-device-to-read-it': 'audio.unavailable',
    'the-data-pack-has-no-sentences-for-this-point-yet': 'grammar.noSentences',
    'could-not-access-microphone': 'live.msgMicDenied',
  };
  const english = parse(read('docs/troubleshooting.md'));
  const chinese = parse(read('docs/zh-TW/troubleshooting.md'));
  const anchors = pairHeadings(english, chinese, 'troubleshooting');
  for (const [language, blocks] of [['en', english], ['zh-TW', chinese]]) {
    const messages = JSON.parse(read(`frontend/src/lib/locales/${language}.json`));
    const headings = new Map(blocks.filter(block => block.type === 'heading').map(block => [anchors.get(block.slug) ?? block.slug, block.text]));
    for (const [anchor, key] of Object.entries(shown)) {
      assert.ok(headings.has(anchor), `no heading #${anchor}`);
      assert.ok(messages[key].startsWith(headings.get(anchor)), `${language}: "${headings.get(anchor)}" is not how the app words ${key}: "${messages[key]}"`);
    }
  }

  const go = ['cmd', 'core', 'internal'].flatMap(folder => readdirSync(new URL(`../${folder}/`, import.meta.url), { recursive: true })
    .filter(file => file.endsWith('.go') && !file.endsWith('_test.go')).map(file => read(`${folder}/${file}`))).join('\n');
  const logged = english.filter(block => block.type === 'table').flatMap(table => table.rows.map(row => row[0].replaceAll('`', '')));
  assert.ok(logged.length);
  for (const line of logged) assert.ok(go.includes(`"${line}`), `the server never logs "${line}"`);
});
