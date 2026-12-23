// Keeps docs/zh-TW in step with the English pages. For every section of an
// English page, docs/zh-TW/sources.json holds a digest of the text its
// translation was last matched with; a section whose digest changed needs its
// translation looked at.
//
//   node scripts/doc-translations.mjs                     fail and list the sections that changed
//   node scripts/doc-translations.mjs --mark features …   record that these pages match again
import { createHash } from 'node:crypto';
import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parse } from './markdown.mjs';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const record = join(root, 'docs/zh-TW/sources.json');

// The pages the website shows, grouped by who reads them, in the order of its
// side menu. The rest of docs/ is for contributors and stays on GitHub, in English.
export const groups = {
  start: ['getting-started', 'first-day', 'troubleshooting'],
  learn: ['features', 'daily-plan', 'drills', 'reading', 'progress', 'ai', 'agents', 'rules'],
  server: ['self-hosting', 'configuration', 'security', 'privacy'],
  content: ['courses', 'data-pack'],
};
export const pages = Object.values(groups).flat();

const read = name => readFileSync(join(root, 'docs', name), 'utf8');

// Maps each section's anchor to a digest of its text. Rewrapping a paragraph
// changes no digest.
export function sections(markdown) {
  const blocks = parse(markdown);
  const found = {};
  blocks.forEach((block, i) => {
    if (block.type !== 'heading') return;
    const next = blocks.findIndex((later, j) => j > i && later.type === 'heading');
    const body = JSON.stringify(blocks.slice(i, next < 0 ? undefined : next)).replaceAll('\\n', ' ');
    found[block.slug] = createHash('sha256').update(body).digest('hex').slice(0, 12);
  });
  return found;
}

// The sections of an English page that changed since `matched` was recorded.
export function changed(markdown, matched = {}) {
  const now = sections(markdown);
  return [...new Set([...Object.keys(now), ...Object.keys(matched)])].filter(anchor => now[anchor] !== matched[anchor]);
}

// Pairs the headings of a page with those of its translation, so both can use
// the English anchors on the website.
export function pairHeadings(english, translated, name) {
  const [from, to] = [english, translated].map(blocks => blocks.filter(block => block.type === 'heading'));
  from.forEach((heading, i) => {
    if (to[i]?.level !== heading.level) throw new Error(`docs/zh-TW/${name}.md: heading ${i + 1} should translate "${heading.text}", found ${to[i] ? `"${to[i].text}"` : 'nothing'}`);
  });
  if (to.length > from.length) throw new Error(`docs/zh-TW/${name}.md: "${to[from.length].text}" is not in the English page`);
  return new Map(to.map((heading, i) => [heading.slug, from[i].slug]));
}

const recorded = () => existsSync(record) ? JSON.parse(readFileSync(record, 'utf8')) : {};
export const stale = name => changed(read(`${name}.md`), recorded()[name]);

function check() {
  const extra = readdirSync(join(root, 'docs/zh-TW')).filter(file => file.endsWith('.md') && !pages.includes(file.slice(0, -3)));
  if (extra.length) throw new Error(`docs/zh-TW has ${extra.join(', ')}, which the website does not show`);
  const behind = pages.filter(name => stale(name).length);
  for (const name of behind) console.error(`docs/${name}.md changed since docs/zh-TW/${name}.md was matched with it: ${stale(name).map(anchor => `#${anchor}`).join(' ')}`);
  if (!behind.length) return;
  console.error(`\nUpdate those sections in docs/zh-TW, or check that they need no change, then run:\n  node scripts/doc-translations.mjs --mark ${behind.join(' ')}`);
  process.exitCode = 1;
}

function mark(names) {
  const matched = recorded();
  for (const name of names) {
    if (!pages.includes(name)) throw new Error(`${name} is not one of ${pages.join(', ')}`);
    pairHeadings(parse(read(`${name}.md`)), parse(read(`zh-TW/${name}.md`)), name);
    matched[name] = sections(read(`${name}.md`));
  }
  const ordered = Object.fromEntries(pages.filter(name => matched[name]).map(name => [name, matched[name]]));
  writeFileSync(record, `${JSON.stringify(ordered, null, 2)}\n`);
  console.log(`marked ${names.join(', ')} as matching the English`);
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [flag, ...names] = process.argv.slice(2);
  if (!flag) check();
  else if (flag === '--mark' && names.length) mark(names);
  else throw new Error('usage: node scripts/doc-translations.mjs [--mark page …]');
}
