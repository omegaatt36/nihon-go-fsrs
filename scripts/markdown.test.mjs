import assert from 'node:assert/strict';
import test from 'node:test';
import { inline, parse, render, slug } from './markdown.mjs';

const html = markdown => {
  const blocks = parse(markdown);
  const ids = new Map(blocks.filter(block => block.type === 'heading').map(block => [block.slug, block.slug]));
  return render(blocks, { ids, link: url => url, picture: src => ({ src, width: 390, height: 200 }), copy: id => `<!--${id}-->` });
};

test('anchors follow GitHub', () => {
  assert.equal(slug('What you get out of the box'), 'what-you-get-out-of-the-box');
  assert.equal(slug('CSV or `TSV`?'), 'csv-or-tsv');
  assert.equal(slug('AI 功能'), 'ai-功能');
  assert.deepEqual(parse('# A\n\n## B\n\n## B').map(block => block.slug), ['a', 'b', 'b-1']);
});

test('renders the blocks the documents use', () => {
  const cases = [
    ['## Audio folder', '<h2 id="audio-folder"><a href="#audio-folder">Audio folder</a></h2>'],
    ['two\nlines', '<p>two\nlines</p>'],
    ['- one\n  more\n- two', '<ul>\n<li>one\nmore</li>\n<li>two</li>\n</ul>'],
    ['![A "home" page](a.png)\n\ntext', '<p class="picture"><img src="a.png" width="390" height="200" loading="lazy" alt="A &quot;home&quot; page"></p>\n<p>text</p>'],
    ['1. one\n2. two', '<ol>\n<li>one</li>\n<li>two</li>\n</ol>'],
    ['```sh\na < b "{{t.x}}"\n\nc\n```', '<div class="code"><pre tabindex="0"><code id="code-1">a &lt; b &quot;&#123;&#123;t.x}}&quot;\n\nc</code></pre><!--code-1--></div>'],
    ['| A | B |\n|---|---|\n| `x` | |', '<table class="cols-2"><thead><tr><th scope="col">A</th><th scope="col">B</th></tr></thead><tbody>\n<tr><td data-label="A"><div><code>x</code></div></td><td></td></tr>\n</tbody></table>'],
  ];
  for (const [markdown, want] of cases) assert.equal(html(markdown), want);
});

test('renders text inside a block', () => {
  const link = url => url.replace('.md', '/');
  assert.equal(inline('**`a*b`** and *it* & <https://x.test/>', link), '<strong><code>a*b</code></strong> and <em>it</em> &amp; <a href="https://x.test/">https://x.test/</a>');
  assert.equal(inline('[`c.json`](a.md#b)', link), '<a href="a/#b"><code>c.json</code></a>');
});

test('refuses what would look different on GitHub or be lost', () => {
  const cases = [
    ['**「好」**的', /emphasis/],
    ['第一行\n第二行', /line break inside a Chinese sentence/],
    ['| A | B |\n|---|---|\n| one |', /1 cells, not 2/],
    ['- one\n  - nested', /unsupported/],
    ['> quoted', /unsupported/],
    ['text ![picture](a.png)', /line and a paragraph of its own/],
    ['text\n![picture](a.png)', /line and a paragraph of its own/],
    ['![picture](a.png)\ntext', /empty line after/],
    ['![](a.png)', /unsupported/],
    ['<b>html</b>', /unsupported/],
    ['an unclosed ** mark', /unsupported/],
    ['```sh\nno end', /unclosed/],
  ];
  for (const [markdown, problem] of cases) assert.throws(() => html(markdown), problem, markdown);
});
