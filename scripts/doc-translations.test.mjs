import assert from 'node:assert/strict';
import test from 'node:test';
import { changed, pairHeadings, sections } from './doc-translations.mjs';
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
