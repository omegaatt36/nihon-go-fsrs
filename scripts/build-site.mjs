// Builds the website into static files for GitHub Pages, in every language of
// site/locales: the introduction page from site/page.html, and the user
// documentation from docs/ (English) and docs/zh-TW/, and one page to try a round
// of a drill from site/trial.html. No npm dependencies. It
// fails on a string only one language has, an unknown placeholder, Markdown it
// cannot show, a link to a missing file or anchor, and anything a page would
// load from another host.
//
//   node scripts/build-site.mjs [output directory]   (default: tmp/site)
//
// RELEASE names the latest release, such as v0.1.18, for the version the pages
// show. Without it they show none.
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join, posix, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { groups, pages as docs, pairHeadings, stale } from './doc-translations.mjs';
import { inline, parse, render as renderMarkdown, words } from './markdown.mjs';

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

const out = resolve(process.argv[2] ?? join(root, 'tmp/site'));
const site = join(root, 'site');
const read = file => readFileSync(join(root, file), 'utf8');
const locales = readdirSync(join(site, 'locales')).map(file => JSON.parse(read(`site/locales/${file}`)));
const templates = Object.fromEntries(['page', 'trial', 'docs', 'side', 'search', 'head', 'header', 'footer'].map(name => [name, read(`site/${name}.html`)]));

const release = process.env.RELEASE ?? '';
if (release && !/^v\d+\.\d+\.\d+$/.test(release)) throw new Error(`RELEASE is not a version: ${release}`);
const releaseLink = text => release && ` <a href="${repo}/releases/tag/${release}"${text}</a>`;

// Fills {{t.…}} from the language's strings and {{v.…}} from the page's values,
// which may hold placeholders of their own, and notes the strings it used.
function filler(strings, values, used) {
  const fill = text => text.replace(/\{\{(t|v)\.([\w.-]+)\}\}/g, (_, source, key) => {
    if (source === 't') used.add(key);
    const value = (source === 't' ? strings : values)[key];
    if (value === undefined) throw new Error(`${strings.lang}: no value for ${source}.${key}`);
    return fill(value);
  });
  return fill;
}

// The values every page has. `path` is the page's own path, without the language.
function shared(strings, path) {
  const here = strings.path + path;
  const up = '../'.repeat(here.split('/').length - 1) || './';
  const other = locales.find(locale => locale !== strings);
  return {
    repo, home, path,
    url: home + here,
    root: up,
    start: path ? up + strings.path : '',
    docs: `${up}${strings.path}docs/`,
    other: up + other.path + path,
    head: templates.head, header: templates.header, footer: templates.footer, search: templates.search,
    version: releaseLink(` class="version wide" title="{{t.release.latest}} ${release}">${release}`),
    latest: releaseLink(`>{{t.release.latest}} ${release}`),
  };
}

// Reads one document and resolves its links: to the page of another document,
// to the published JSON Schema, or to GitHub for everything the site does not hold.
function readDoc(name, strings) {
  const file = `docs/${strings.path}${name}.md`;
  const blocks = parse(read(file));
  const ids = strings.path
    ? pairHeadings(parse(read(`docs/${name}.md`)), blocks, name)
    : new Map(blocks.filter(block => block.type === 'heading').map(block => [block.slug, block.slug]));
  return { name, file, blocks, ids, title: blocks[0].text };
}

function linker(doc, all, values) {
  const anchor = (target, hash) => {
    if (!hash) return '';
    const id = target.ids.get(decodeURIComponent(hash));
    if (!id) throw new Error(`${doc.file} links to missing ${target.file}#${hash}`);
    return `#${id}`;
  };
  return url => {
    if (/^https?:/.test(url)) return url;
    const [path, hash] = url.split('#');
    if (!path) return anchor(doc, hash);
    const file = posix.join(posix.dirname(doc.file), path);
    const target = all.find(other => other.file === file);
    if (target) return `${values.docs}${target.name}/${anchor(target, hash)}`;
    if (docs.some(name => file === `docs/${name}.md`)) throw new Error(`${doc.file} links to the English ${file}`);
    if (!existsSync(join(root, file))) throw new Error(`${doc.file} links to missing ${file}`);
    if (file.startsWith('docs/schema/')) return values.root + file.slice('docs/'.length);
    if (hash && !parse(read(file)).some(block => block.slug === hash)) throw new Error(`${doc.file} links to missing ${file}#${hash}`);
    return `${repo}/blob/main/${file}${hash ? `#${hash}` : ''}`;
  };
}

// Finds a screenshot a document shows and its size. They are taken at two pixels
// per CSS pixel.
function pictures(doc, values) {
  return url => {
    const file = posix.join(posix.dirname(doc.file), url);
    if (!/^docs\/screenshots\/.+\.png$/.test(file)) throw new Error(`${doc.file} shows ${url}, which is not a PNG in docs/screenshots`);
    if (!existsSync(join(root, file))) throw new Error(`${doc.file} shows missing ${file}`);
    const png = readFileSync(join(root, file));
    return { src: values.root + file.slice('docs/'.length), width: png.readUInt32BE(16) / 2, height: png.readUInt32BE(20) / 2 };
  };
}

const copyButton = id => `<button type="button" class="copy" data-copy="${id}" data-done="{{t.run.copied}}" hidden>{{t.run.copy}}</button>`;

// Renders every group of pages, each under its name.
const grouped = (all, render) => Object.entries(groups).map(([group, names]) => render(group, names.map(name => all.find(doc => doc.name === name)))).join('\n');

function menu(all, current, values, link) {
  const entry = doc => {
    const title = inline(doc.title, link);
    if (doc !== current) return `<li><a href="${values.docs}${doc.name}/">${title}</a></li>`;
    const parts = doc.blocks.filter(block => block.type === 'heading' && block.level === 2).map(block => `<li><a href="#${doc.ids.get(block.slug)}">${inline(block.text, link)}</a></li>`);
    return `<li><a href="${values.docs}${doc.name}/" aria-current="page">${title}</a>\n<ul>\n${parts.join('\n')}\n</ul></li>`;
  };
  return grouped(all, (group, docs) => `<p id="menu-${group}">{{t.docs.group.${group}}}</p>\n<ul aria-labelledby="menu-${group}">\n${docs.map(entry).join('\n')}\n</ul>`);
}

function docPage(doc, all, strings, fill) {
  const values = shared(strings, `docs/${doc.name}/`);
  const link = linker(doc, all, values);
  const at = all.indexOf(doc);
  const turn = (to, rel) => to ? `<a rel="${rel}" href="${values.docs}${to.name}/"><small>{{t.docs.${rel}}}</small>${inline(to.title, link)}</a>` : '';
  const notice = `<p class="warn">${fill('{{t.docs.stale}}').replace('{url}', `${values.root}docs/${doc.name}/`)}</p>\n`;
  return {
    ...values,
    title: `${doc.title} · nihon-go-fsrs`,
    description: `{{t.docs.${doc.name}}}`,
    side: templates.side,
    menu: menu(all, doc, values, link),
    notice: strings.path && stale(doc.name).length ? notice : '',
    body: renderMarkdown(doc.blocks, { ids: doc.ids, link, picture: pictures(doc, values), copy: copyButton }),
    after: `<nav class="turn" aria-label="{{t.docs.turn}}">${turn(all[at - 1], 'prev')}${turn(all[at + 1], 'next')}</nav>\n<p class="source"><a href="${repo}/blob/main/${doc.file}">{{t.docs.source}}</a></p>${release && `\n<p class="source">${fill('{{t.release.docs}}').replace('{version}', release)}</p>`}`,
  };
}

function docIndex(all, strings) {
  const values = shared(strings, 'docs/');
  const entry = doc => `<li><a href="${doc.name}/">${inline(doc.title)}</a><p>{{t.docs.${doc.name}}}</p></li>`;
  return {
    ...values,
    title: '{{t.docs.title}} · nihon-go-fsrs',
    description: '{{t.docs.lead}}',
    side: '',
    notice: '',
    body: `<h1>{{t.docs.title}}</h1>\n<p>{{t.docs.lead}}</p>\n${grouped(all, (group, docs) => `<h2>{{t.docs.group.${group}}}</h2>\n<ul class="shelf">\n${docs.map(entry).join('\n')}\n</ul>`)}\n<p>{{t.docs.contribute}}</p>`,
    after: '',
  };
}

// The rules of the trial round in one language. Taiwan reads Mandarin in Zhuyin
// first, everyone else in Pinyin.
function trial(strings) {
  const rules = JSON.parse(read('site/trial.json')).map(rule => ({
    id: rule.id, from: rule.from[strings.lang], to: rule.to[strings.lang], text: rule.text[strings.lang],
    kanji: rule.kanji.map(({ zhuyin, pinyin, ...kanji }) => ({ ...kanji, sound: strings.lang === 'zh-TW' ? `${zhuyin} ${pinyin}` : pinyin })),
  }));
  return {
    ...shared(strings, 'try/'),
    title: '{{t.trial.title}} · nihon-go-fsrs',
    description: '{{t.trial.lead}}',
    rules: JSON.stringify(rules).replaceAll('<', '\\u003c'),
    cards: rules.map(rule => `<div class="rule"><h3>${rule.from} → ${rule.to}</h3><p>${rule.text}</p></div>`).join('\n  '),
  };
}

// Every section of a language's documentation as [page title, heading, address,
// text], for site/search.js.
function searchIndex(all) {
  return all.flatMap(doc => {
    const sections = [];
    for (const block of doc.blocks) {
      if (block.type === 'heading') {
        const top = block.level === 1;
        sections.push([words(doc.title), words(block.text), `${doc.name}/${top ? '' : `#${doc.ids.get(block.slug)}`}`, []]);
      } else if (block.type !== 'image') {
        const texts = { list: block.items, table: block.rows?.flat().filter(Boolean) }[block.type] ?? [block.text];
        sections.at(-1)[3].push(...texts.map(text => (block.type === 'code' ? text : words(text)).replace(/\s+/g, ' ')));
      }
    }
    return sections.map(([page, heading, address, texts]) => [page, heading, address, texts.join(' ')]);
  });
}

function build(strings) {
  // The release's strings go unused in a build that is not told of one.
  const used = new Set(['lang', 'path', 'release.latest', 'release.docs']);
  const make = (path, template, values) => ({ path: strings.path + path, html: filler(strings, values, used)(template) });
  const all = docs.map(name => readDoc(name, strings));
  const landing = {
    ...shared(strings, ''),
    title: '{{t.title}}', description: '{{t.description}}',
    curve: curve(), stamps, kana,
    ninety: down(0.9).toFixed(2),
    last_day: strings['curve.day']?.replace('{n}', String(lastDay)),
  };
  const made = [
    make('', templates.page, landing),
    make('try/', templates.trial, trial(strings)),
    make('docs/', templates.docs, docIndex(all, strings)),
    ...all.map(doc => make(`docs/${doc.name}/`, templates.docs, docPage(doc, all, strings, filler(strings, {}, used)))),
  ];
  const unused = Object.keys(strings).filter(key => !used.has(key));
  if (unused.length) throw new Error(`${strings.lang}: unused strings ${unused.join(', ')}`);
  mkdirSync(join(out, strings.path, 'docs'), { recursive: true });
  writeFileSync(join(out, strings.path, 'docs/search.json'), JSON.stringify(searchIndex(all)));
  return made;
}

const anchors = html => new Set([...html.matchAll(/\sid="([^"]+)"/g)].map(match => match[1]));

function checkPage({ path, html }, all) {
  const fail = problem => { throw new Error(`/${path} ${problem}`); };
  if (html.includes('{{')) fail('has an unfilled placeholder');
  for (const [tag, attribute, url] of html.matchAll(/<[^>]*?\s(href|src)="([^"]*)"[^>]*>/g)) {
    const loads = attribute === 'src' || /rel="(stylesheet|icon)"/.test(tag);
    if (/^https?:/.test(url)) {
      if (loads) fail(`loads ${url} from another host`);
      const file = url.startsWith(repo) && url.match(/\/blob\/main\/([^#]+)/)?.[1];
      if (file && !existsSync(join(root, file))) fail(`links to missing ${file}`);
      continue;
    }
    const [target, hash] = url.split('#');
    const to = target ? posix.join('/', path, target) : `/${path}`;
    const page = all.find(other => `/${other.path}` === to);
    if (!page && (to.endsWith('/') || !existsSync(join(out, to)))) fail(`links to missing ${url}`);
    if (hash && !anchors(page.html).has(hash)) fail(`links to missing ${url}`);
  }
}

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
for (const file of ['style.css', 'motion.js', 'search.js', 'trial.js', 'favicon.svg']) cpSync(join(site, file), join(out, file));
for (const folder of ['screenshots', 'schema']) cpSync(join(root, 'docs', folder), join(out, folder), { recursive: true });

const built = locales.flatMap(build);
for (const { path, html } of built) {
  mkdirSync(join(out, path), { recursive: true });
  writeFileSync(join(out, path, 'index.html'), html);
}
for (const page of built) checkPage(page, built);
console.log(`built ${built.length} pages in ${out}`);
