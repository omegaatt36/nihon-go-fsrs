// Turns the Markdown that docs/ uses into HTML: headings, paragraphs, flat
// lists, tables, fenced code, links, code spans, bold and italics. It throws on
// anything else, and where GitHub would show the page differently, so the
// website and GitHub never disagree about a page.

const escape = text => text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;')
  // The page templates fill in {{…}}; text from a document must not look like one.
  .replaceAll('{{', '&#123;&#123;');

const han = '[\\p{sc=Han}\\p{sc=Hiragana}\\p{sc=Katakana}，。、；：？！「」（）]';
const brokenSentence = new RegExp(`${han}\\n${han}`, 'u');
const punctuation = /[\p{P}\p{S}]/u;
const listItem = /^(?:(-)|(\d+)\.) (.+)$/;

// The anchor GitHub gives a heading, before it numbers repeated ones.
export const slug = text => text.replace(/`|\*/g, '').toLowerCase().replace(/[^\p{L}\p{M}\p{N}\p{Pc}\- ]/gu, '').replaceAll(' ', '-');

function cells(line) {
  if (line.includes('\\|')) throw new Error(`a | inside a table cell: ${line}`);
  return line.replace(/^\|/, '').replace(/\|\s*$/, '').split('|').map(cell => cell.trim());
}

// Splits a document into blocks. Text inside them is still Markdown.
export function parse(markdown) {
  const lines = markdown.replace(/\n+$/, '').split('\n');
  const blocks = [];
  const seen = new Map();
  let i = 0;
  const text = first => {
    const body = [first];
    while (lines[i + 1]?.trim() && !/^(#|```|\||- |\d+\. )/.test(lines[i + 1].trim())) body.push(lines[++i].trim());
    const joined = body.join('\n');
    if (brokenSentence.test(joined)) throw new Error(`a line break inside a Chinese sentence shows as a space: ${joined.slice(0, 60)}`);
    return joined;
  };
  for (; i < lines.length; i++) {
    const line = lines[i];
    if (!line.trim()) continue;
    const heading = line.match(/^(#{1,4}) (.+)$/);
    const fence = line.match(/^```(\w*)$/);
    const item = line.match(listItem);
    const image = line.match(/^!\[([^\]]+)\]\(([^()\s]+)\)$/);
    if (heading) {
      const base = slug(heading[2]);
      const repeats = seen.get(base) ?? 0;
      seen.set(base, repeats + 1);
      blocks.push({ type: 'heading', level: heading[1].length, text: heading[2], slug: repeats ? `${base}-${repeats}` : base });
    } else if (fence) {
      const end = lines.indexOf('```', i + 1);
      if (end < 0) throw new Error(`unclosed code block at line ${i + 1}`);
      blocks.push({ type: 'code', text: lines.slice(i + 1, end).join('\n') });
      i = end;
    } else if (line.startsWith('|')) {
      const head = cells(line);
      if (!/^\|(\s*:?-+:?\s*\|)+$/.test(lines[++i] ?? '')) throw new Error(`a table needs a row of dashes: ${line}`);
      const rows = [];
      while (lines[i + 1]?.startsWith('|')) rows.push(cells(lines[++i]));
      for (const row of [cells(lines[i - rows.length]), ...rows]) if (row.length !== head.length) throw new Error(`a table row has ${row.length} cells, not ${head.length}: ${row.join(' | ')}`);
      blocks.push({ type: 'table', head, rows });
    } else if (image) {
      if (lines[i + 1]?.trim()) throw new Error(`a picture needs an empty line after it: ${line}`);
      blocks.push({ type: 'image', alt: image[1], url: image[2] });
    } else if (item) {
      const ordered = Boolean(item[2]);
      if (ordered && item[2] !== '1') throw new Error(`a numbered list starts at 1: ${line}`);
      const items = [text(item[3])];
      for (let next; (next = lines[i + 1]?.match(listItem)) && Boolean(next[2]) === ordered;) {
        i++;
        items.push(text(next[3]));
      }
      blocks.push({ type: 'list', ordered, items });
    } else {
      if (/^(\s|>|[*+] |<(?!https?:)|!\[|---|\d+\)|\[[^\]]+\]:)/.test(line)) throw new Error(`unsupported Markdown at line ${i + 1}: ${line}`);
      blocks.push({ type: 'paragraph', text: text(line) });
    }
  }
  return blocks;
}

// GitHub leaves the asterisks in the text when emphasis ends in punctuation and
// a letter follows, which Chinese runs into often: **「好」**的.
function checkEmphasis(source, start, end, mark) {
  const [before, first, last, after] = [source[start - 1], source[start + mark.length], source[end - mark.length - 1], source[end]];
  const open = !before || /\s/.test(before) || punctuation.test(before);
  const close = !after || /\s/.test(after) || punctuation.test(after);
  if (/\s/.test(first) || /\s/.test(last) || (punctuation.test(first) && !open) || (punctuation.test(last) && !close)) {
    throw new Error(`GitHub does not read this as emphasis, move the punctuation outside it: ${source.slice(Math.max(0, start - 4), end + 4)}`);
  }
}

const span = /(`+)([^`]+)\1|<(https?:\/\/[^\s>]+)>|\[((?:[^\][`]|`[^`]*`)+)\]\(([^()\s]+)\)|\*\*(.+?)\*\*|\*([^*]+)\*/gs;

// The words of a text, without the Markdown around them.
export const words = source => source.replace(span, (_, ticks, code, auto, label, url, bold, italic) => code ?? auto ?? words(label ?? bold ?? italic));

export function inline(source, link) {
  let html = '';
  let from = 0;
  const plain = text => {
    if (/[*`]|\]\(|<\w|\\/.test(text)) throw new Error(`unsupported Markdown in: ${text}`);
    html += escape(text);
  };
  for (const match of source.matchAll(span)) {
    const [whole, , code, auto, label, url, bold, italic] = match;
    const end = match.index + whole.length;
    if (label && source[match.index - 1] === '!') throw new Error(`a picture needs a line and a paragraph of its own: ${whole}`);
    plain(source.slice(from, match.index));
    if (code) html += `<code>${escape(code)}</code>`;
    else if (auto) html += `<a href="${escape(auto)}">${escape(auto)}</a>`;
    else if (label) html += `<a href="${escape(link(url))}">${inline(label, link)}</a>`;
    else {
      checkEmphasis(source, match.index, end, bold ? '**' : '*');
      html += bold ? `<strong>${inline(bold, link)}</strong>` : `<em>${inline(italic, link)}</em>`;
    }
    from = end;
  }
  plain(source.slice(from));
  return html;
}

// Renders blocks. `ids` gives each heading its id, `link` turns a link's target
// into an address, `picture` gives a picture's address and size in CSS pixels, and
// `copy` returns what follows a code block with that id.
export function render(blocks, { ids, link, picture, copy }) {
  const say = text => inline(text, link);
  let codes = 0;
  return blocks.map(block => {
    switch (block.type) {
      case 'heading': {
        const id = escape(ids.get(block.slug));
        const text = say(block.text);
        return block.level === 1 ? `<h1 id="${id}">${text}</h1>` : `<h${block.level} id="${id}"><a href="#${id}">${text}</a></h${block.level}>`;
      }
      case 'code': {
        const id = `code-${++codes}`;
        return `<div class="code"><pre tabindex="0"><code id="${id}">${escape(block.text)}</code></pre>${copy(id)}</div>`;
      }
      case 'image': {
        const { src, width, height } = picture(block.url);
        return `<p class="picture"><img src="${escape(src)}" width="${width}" height="${height}" loading="lazy" alt="${escape(block.alt)}"></p>`;
      }
      case 'table': {
        const label = block.head.map(cell => escape(cell.replace(/[`*]/g, '')));
        const row = cells => `<tr>${cells.map((cell, i) => cell ? `<td data-label="${label[i]}"><div>${say(cell)}</div></td>` : '<td></td>').join('')}</tr>`;
        return `<table class="cols-${block.head.length}"><thead><tr>${block.head.map(cell => `<th scope="col">${say(cell)}</th>`).join('')}</tr></thead><tbody>\n${block.rows.map(row).join('\n')}\n</tbody></table>`;
      }
      case 'list': {
        const tag = block.ordered ? 'ol' : 'ul';
        return `<${tag}>\n${block.items.map(item => `<li>${say(item)}</li>`).join('\n')}\n</${tag}>`;
      }
      default: return `<p>${say(block.text)}</p>`;
    }
  }).join('\n');
}
