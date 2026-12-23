// Searches the documentation in the browser. The build writes every section of
// a language's pages to docs/search.json, which loads when a reader first uses
// the box. Nothing typed here leaves the page.

const latin = /^[a-z0-9]/;
const wide = /[\p{sc=Han}\p{sc=Hiragana}\p{sc=Katakana}]/u;
const folded = text => text.normalize('NFKC').toLowerCase();

// Where a word of the query is in a text, or -1. A Latin word has to start a
// word there, so "ai" does not find "daily". Japanese and Chinese have no spaces
// to go by.
function position(text, term) {
  for (let at = text.indexOf(term); at >= 0; at = text.indexOf(term, at + 1)) {
    if (!latin.test(term) || !/[\p{L}\p{N}]/u.test(text[at - 1] ?? '')) return at;
  }
  return -1;
}

// Finds the sections that hold every word of the query, best first. A section is
// [page title, heading, address, text]; a page's own title counts most.
export function find(sections, query, limit = 12) {
  const terms = folded(query).split(/\s+/).filter(Boolean);
  if (!terms.length) return [];
  const found = [];
  for (const [order, [page, heading, address, text]] of sections.entries()) {
    const fields = [[folded(heading), 8], [folded(page), 5], [folded(text), 1]];
    let score = 0;
    const every = terms.every(term => {
      const weigh = word => fields.reduce((sum, [field, weight]) => position(field, word) < 0 ? sum : sum + weight, 0);
      const whole = weigh(term);
      if (whole) { score += whole; return true; }
      if (!wide.test(term) || term.length < 3) return false;
      // 匯入課本 is not written as one in 匯入自己的課本, so its pairs may stand apart.
      const pairs = [...term].slice(1).map((char, i) => weigh([...term][i] + char));
      if (pairs.filter(Boolean).length < 0.6 * pairs.length) return false;
      score += pairs.reduce((sum, weight) => sum + weight, 0) / pairs.length / 2;
      return true;
    });
    if (every) found.push({ page, heading, address, text, score: heading === page ? score + 1 : score, order });
  }
  return found.sort((a, b) => b.score - a.score || a.order - b.order).slice(0, limit);
}

// Cuts a text down to what is around the first word found, as pieces that say
// whether they are a match.
export function excerpt(text, query, length = wide.test(text) ? 70 : 120) {
  // Lower case can change how long a text is, and then its places no longer fit.
  const plain = folded(text).length === text.length ? folded(text) : text;
  const terms = folded(query).split(/\s+/).filter(Boolean);
  const first = Math.min(...terms.map(term => position(plain, term)).filter(at => at >= 0), text.length);
  let start = first === text.length ? 0 : Math.max(0, first - Math.floor(length / 3));
  if (start && !wide.test(text[start])) start = text.indexOf(' ', start) + 1 || start;
  let end = Math.min(text.length, start + length);
  if (end < text.length && !wide.test(text[end])) end = Math.max(text.lastIndexOf(' ', end), start + Math.floor(length / 2));
  const pieces = [];
  let from = start;
  while (from < end) {
    const next = terms.map(term => [position(plain.slice(from, end), term), term.length]).filter(([at]) => at >= 0).sort((a, b) => a[0] - b[0] || b[1] - a[1])[0];
    if (!next) break;
    if (next[0]) pieces.push([text.slice(from, from + next[0]), false]);
    pieces.push([text.slice(from + next[0], from + next[0] + next[1]), true]);
    from += next[0] + next[1];
  }
  if (from < end) pieces.push([text.slice(from, end), false]);
  if (start) pieces.unshift(['… ', false]);
  if (end < text.length) pieces.push([' …', false]);
  return pieces;
}

function start(form) {
  const box = form.querySelector('input');
  const list = form.querySelector('ul');
  const status = form.querySelector('[role=status]');
  const base = new URL(form.dataset.docs, location.href);
  let sections;
  const load = () => sections ??= fetch(new URL('search.json', base)).then(response => {
    if (!response.ok) throw new Error(`${response.status}`);
    return response.json();
  }).catch(error => { sections = undefined; throw error; });

  const marked = (tag, pieces) => {
    const element = document.createElement(tag);
    for (const [text, match] of pieces) {
      if (!match) { element.append(text); continue; }
      const mark = document.createElement('mark');
      mark.textContent = text;
      element.append(mark);
    }
    return element;
  };
  const result = (found, query) => {
    const item = document.createElement('li');
    const link = document.createElement('a');
    link.href = new URL(found.address, base);
    link.append(marked('b', excerpt(found.heading, query, 200)));
    if (found.page !== found.heading) link.append(marked('small', [[found.page, false]]));
    link.append(marked('span', excerpt(found.text, query)));
    link.addEventListener('click', close);
    item.append(link);
    return item;
  };
  const close = () => { list.replaceChildren(); status.textContent = ''; form.classList.remove('open'); };
  const show = async () => {
    const query = box.value.trim();
    if (!query) return close();
    let all;
    try { all = await load(); } catch { status.textContent = form.dataset.failed; form.classList.add('open'); return; }
    if (query !== box.value.trim()) return; // typed on while it loaded
    const found = find(all, query);
    list.replaceChildren(...found.map(one => result(one, query)));
    status.textContent = found.length ? form.dataset.found.replace('{n}', found.length) : form.dataset.none;
    form.classList.add('open');
  };

  box.addEventListener('focus', () => { load().catch(() => {}); if (box.value) show(); });
  box.addEventListener('input', show);
  form.addEventListener('submit', async event => {
    event.preventDefault();
    await show();
    list.querySelector('a')?.click();
  });
  form.addEventListener('keydown', event => {
    if (event.isComposing) return; // the keys belong to a Chinese or Japanese keyboard
    const links = [...list.querySelectorAll('a')];
    const at = links.indexOf(document.activeElement);
    if (event.key === 'Escape') { close(); box.focus(); close(); }
    else if (event.key === 'ArrowDown' && at < links.length - 1) links[at + 1].focus();
    else if (event.key === 'ArrowUp' && at >= 0) (links[at - 1] ?? box).focus();
    else return;
    event.preventDefault();
  });
  document.addEventListener('pointerdown', event => { if (!form.contains(event.target)) close(); });
  document.addEventListener('keydown', event => {
    if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey || event.target.closest('input, textarea, select, [contenteditable]')) return;
    event.preventDefault();
    box.focus();
  });
  if (box.value) show();
}

if (typeof document !== 'undefined') for (const form of document.querySelectorAll('.find')) start(form);
