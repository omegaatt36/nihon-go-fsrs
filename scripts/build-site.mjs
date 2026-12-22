// Builds the introduction website (site/) into static files for GitHub Pages:
// one page per file in site/locales, from the shared site/page.html. No npm
// dependencies. It fails on a string only one language has, an unknown
// placeholder, a link to a missing file or anchor, and anything the page would
// load from another host.
//
//   node scripts/build-site.mjs [output directory]   (default: tmp/site)
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const repo = 'https://github.com/omegaatt36/nihon-go-fsrs';
const home = 'https://omegaatt36.github.io/nihon-go-fsrs/';
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');

// A card answered right every time under core/learning (default FSRS-6 weights,
// 90% target, no fuzz): the day of each review and the stability it leaves, in
// days. Day 0 already holds the ten-minute learning step.
const reviews = [[0, 2.31], [2, 10.97], [13, 46.32], [59, 163.0], [222, 497.88]];
const lastDay = 300;
const decay = 0.1542;
const factor = 0.9 ** (-1 / decay) - 1;
const recall = (days, stability) => (1 + factor * days / stability) ** -decay;
// The chart's box runs 0 to 100 both ways: the root of the day across, so early
// reviews stay apart, and 100% to 88% recall down.
const across = day => 100 * Math.sqrt(day / lastDay);
const down = chance => 100 * (1 - chance) / 0.12;

function curve() {
  const points = [];
  reviews.forEach(([day, stability], i) => {
    const end = reviews[i + 1]?.[0] ?? lastDay;
    for (let step = 0; step <= 24; step++) {
      const x = across(day) + (across(end) - across(day)) * step / 24;
      points.push([x, down(recall(lastDay * (x / 100) ** 2 - day, stability))]);
    }
  });
  return 'M' + points.map(([x, y]) => `${(x * 10).toFixed(1)} ${y.toFixed(2)}`).join(' L');
}

const stamps = reviews.slice(1).map(([day]) => `<b class="stamp" data-stamp="${across(day).toFixed(2)}" style="left:${across(day).toFixed(2)}%">${day}</b>`).join('');
const rows = ['あかさたなはまやらわん', 'いきしちにひみ　り　　', 'うくすつぬふむゆる　　', 'えけせてねへめ　れ　　', 'おこそとのほもよろを　'];
const kana = rows.flatMap((row, y) => [...row].map((char, x) => char === '　' ? '<i></i>' : `<span style="--i:${x + y}">${char}</span>`)).join('');

function render(template, strings, values) {
  const used = new Set();
  const fill = text => text.replace(/\{\{(t|v)\.([\w.]+)\}\}/g, (_, source, key) => {
    if (source === 't') used.add(key);
    const value = (source === 't' ? strings : values)[key];
    if (value === undefined) throw new Error(`${strings.lang}: no value for ${source}.${key}`);
    return fill(value);
  });
  const html = fill(template);
  const unused = Object.keys(strings).filter(key => !used.has(key) && key !== 'path');
  if (unused.length) throw new Error(`${strings.lang}: unused strings ${unused.join(', ')}`);
  return html;
}

function checkPage(name, html, dir) {
  const ids = [...html.matchAll(/\sid="([^"]+)"/g)].map(match => match[1]);
  for (const [tag, attribute, url] of html.matchAll(/<[^>]*?\s(href|src)="([^"]*)"[^>]*>/g)) {
    const loads = attribute === 'src' || /rel="(stylesheet|icon)"/.test(tag);
    if (/^https?:/.test(url)) {
      if (loads) throw new Error(`${name} loads ${url} from another host`);
      const file = url.match(/\/blob\/main\/([^#]+)/)?.[1];
      if (file && !existsSync(join(root, file))) throw new Error(`${name} links to missing ${file}`);
    } else if (url.startsWith('#')) {
      if (!ids.includes(url.slice(1))) throw new Error(`${name} links to missing ${url}`);
    } else if (!existsSync(join(dir, url, url === '' || url.endsWith('/') ? 'index.html' : ''))) throw new Error(`${name} links to missing ${url}`);
  }
}

const out = resolve(process.argv[2] ?? join(root, 'tmp/site'));
const site = join(root, 'site');
const template = readFileSync(join(site, 'page.html'), 'utf8');
const locales = readdirSync(join(site, 'locales')).map(file => JSON.parse(readFileSync(join(site, 'locales', file), 'utf8')));

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
for (const file of ['style.css', 'motion.js', 'favicon.svg']) cpSync(join(site, file), join(out, file));
cpSync(join(root, 'docs/screenshots'), join(out, 'screenshots'), { recursive: true });

const pages = locales.map(strings => {
  const html = render(template, strings, {
    repo, home,
    docs: `${repo}/blob/main/docs/`,
    url: home + strings.path,
    root: strings.path ? '../' : './',
    curve: curve(),
    ninety: down(0.9).toFixed(2),
    stamps, kana,
    last_day: strings['curve.day']?.replace('{n}', String(lastDay)),
  });
  const dir = join(out, strings.path);
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, 'index.html'), html);
  return [strings.lang, html, dir];
});
for (const page of pages) checkPage(...page);
console.log(`built ${pages.length} pages in ${out}`);
