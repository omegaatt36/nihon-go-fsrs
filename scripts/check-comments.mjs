import { readdirSync, readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { extname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(fileURLToPath(import.meta.url), '../..');
const req = createRequire(join(root, 'frontend/package.json'));
const ts = req('typescript');
const svelte = req('svelte/compiler');

export const MAX_WHY_COMMENTS = 9;
export const MAX_WHY_PER_FILE = 4;
export const MAX_WHY_LINES = 3;

const CHECKED_EXTS = new Set(['.ts', '.svelte', '.mjs', '.js', '.css', '.sh']);
const SKIP_DIR_NAMES = new Set(['.git', 'node_modules', '.svelte-kit', 'tmp', 'build']);
const SKIP_REL_PATHS = new Set(['internal/app/webapp/frontend', 'internal/repository/sqlite/sqlitedb']);

function isTestPath(relPath) {
  return relPath.endsWith('.test.mjs') || relPath.endsWith('.test.ts') || relPath.startsWith('frontend/tests/');
}

function lineOffsets(src) {
  const starts = [0];
  for (let i = 0; i < src.length; i++) {
    if (src.charCodeAt(i) === 10) starts.push(i + 1);
  }
  return starts;
}

function lineOf(starts, offset) {
  let lo = 0;
  let hi = starts.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (starts[mid] <= offset) lo = mid + 1;
    else hi = mid - 1;
  }
  return hi + 1;
}

function isScriptDirective(text) {
  const t = text.trim();
  return (
    /^\/\/\s*svelte-ignore\b/.test(t) ||
    /^\/\/\s*@ts-expect-error\b/.test(t) ||
    /^\/\/\s*@ts-ignore\b/.test(t) ||
    /^\/\/\s*@ts-nocheck\b/.test(t) ||
    /^\/\/\/\s*<reference\b/.test(t) ||
    /^\/\*\s*@vite-ignore\s*\*\/$/.test(t) ||
    /^\/\*#__PURE__\*\/$/.test(t)
  );
}

function isHtmlDirective(text) {
  return /^<!--\s*svelte-ignore\b/.test(text.trim());
}

function isShellDirective(text, startLine) {
  return startLine === 1 && text.startsWith('#!');
}

function isDirective(comment, startLine) {
  if (comment.kind === 'script') return isScriptDirective(comment.text);
  if (comment.kind === 'html') return isHtmlDirective(comment.text);
  if (comment.kind === 'shell') return isShellDirective(comment.text, startLine);
  return false;
}

function extractTSComments(relPath, src) {
  const sf = ts.createSourceFile(relPath, src, ts.ScriptTarget.Latest, true);
  const found = new Map();
  const add = (ranges) => {
    if (!ranges) return;
    for (const r of ranges) {
      found.set(`${r.pos}:${r.end}`, { start: r.pos, end: r.end, kind: 'script', text: src.slice(r.pos, r.end) });
    }
  };
  const walk = (node) => {
    add(ts.getLeadingCommentRanges(src, node.pos));
    add(ts.getTrailingCommentRanges(src, node.end));
    for (const child of node.getChildren(sf)) walk(child);
  };
  walk(sf);
  return [...found.values()].sort((a, b) => a.start - b.start);
}

function extractCSSComments(src, baseOffset = 0) {
  const found = [];
  let i = 0;
  let quote = null;
  while (i < src.length) {
    const ch = src[i];
    if (quote) {
      if (ch === '\\') {
        i += 2;
        continue;
      }
      if (ch === quote) quote = null;
      i++;
      continue;
    }
    if (ch === '"' || ch === "'") {
      quote = ch;
      i++;
      continue;
    }
    if (ch === '/' && src[i + 1] === '*') {
      const endIdx = src.indexOf('*/', i + 2);
      const end = endIdx === -1 ? src.length : endIdx + 2;
      found.push({ start: baseOffset + i, end: baseOffset + end, kind: 'css', text: src.slice(i, end) });
      i = end;
      continue;
    }
    i++;
  }
  return found;
}

function extractSvelteComments(src) {
  const ast = svelte.parse(src, { modern: true });
  const found = new Map();
  const push = (item) => found.set(`${item.start}:${item.end}`, item);
  for (const c of ast.comments || []) {
    push({ start: c.start, end: c.end, kind: 'script', text: src.slice(c.start, c.end) });
  }
  const walk = (node) => {
    if (!node || typeof node !== 'object') return;
    if (node.type === 'Comment' && typeof node.start === 'number' && typeof node.end === 'number') {
      push({ start: node.start, end: node.end, kind: 'html', text: src.slice(node.start, node.end) });
    }
    for (const v of Object.values(node)) {
      if (Array.isArray(v)) v.forEach(walk);
      else if (v && typeof v === 'object') walk(v);
    }
  };
  walk(ast.fragment);
  if (ast.css && ast.css.content) {
    const cssText = src.slice(ast.css.content.start, ast.css.content.end);
    for (const c of extractCSSComments(cssText, ast.css.content.start)) push(c);
  }
  return [...found.values()].sort((a, b) => a.start - b.start);
}

function extractShellComments(src) {
  const found = [];
  let i = 0;
  let quote = null;
  let braceDepth = 0;
  let lineStart = true;
  while (i < src.length) {
    const ch = src[i];
    if (ch === '\n') {
      quote = null;
      lineStart = true;
      i++;
      continue;
    }
    if (quote === "'") {
      if (ch === "'") quote = null;
      i++;
      continue;
    }
    if (quote === '"') {
      if (ch === '\\') {
        i += 2;
        continue;
      }
      if (ch === '"') quote = null;
      i++;
      continue;
    }
    if (ch === '\\') {
      lineStart = false;
      i += 2;
      continue;
    }
    if (ch === "'" || ch === '"') {
      quote = ch;
      lineStart = false;
      i++;
      continue;
    }
    if (ch === '$' && src[i + 1] === '{') {
      braceDepth++;
      lineStart = false;
      i += 2;
      continue;
    }
    if (braceDepth > 0) {
      if (ch === '{') braceDepth++;
      else if (ch === '}') braceDepth--;
      i++;
      continue;
    }
    if (ch === '#') {
      const prev = i > 0 ? src[i - 1] : '\n';
      if (lineStart || ' \t;|&()'.includes(prev)) {
        let end = src.indexOf('\n', i);
        if (end === -1) end = src.length;
        found.push({ start: i, end, kind: 'shell', text: src.slice(i, end) });
        i = end;
        continue;
      }
    }
    if (ch !== ' ' && ch !== '\t') lineStart = false;
    i++;
  }
  return found;
}

export function extractComments(relPath, source) {
  const ext = extname(relPath);
  if (ext === '.ts' || ext === '.mjs' || ext === '.js') return extractTSComments(relPath, source);
  if (ext === '.svelte') return extractSvelteComments(source);
  if (ext === '.css') return extractCSSComments(source, 0);
  if (ext === '.sh') return extractShellComments(source);
  return [];
}

function groupComments(src, starts, comments) {
  const groups = [];
  for (const c of comments) {
    const startLine = lineOf(starts, c.start);
    const endLine = lineOf(starts, c.end > c.start ? c.end - 1 : c.start);
    const dir = isDirective(c, startLine);
    const singleLine = (c.kind === 'script' && c.text.startsWith('//')) || c.kind === 'shell';
    const prev = groups[groups.length - 1];
    if (
      prev &&
      singleLine &&
      prev.singleLine &&
      prev.kind === c.kind &&
      !(prev.kind === 'shell' && prev.items[0].isDirective) &&
      startLine === prev.endLine + 1 &&
      src.slice(starts[startLine - 1], c.start).trim() === ''
    ) {
      prev.endLine = endLine;
      prev.items.push({ line: startLine, text: c.text, isDirective: dir });
    } else {
      groups.push({
        startLine,
        endLine,
        kind: c.kind,
        singleLine,
        items: [{ line: startLine, text: c.text, isDirective: dir }],
      });
    }
  }
  return groups;
}

function validateWhyLines(relPath, items, prefix, violations) {
  const first = items[0];
  if (!first.text.startsWith(`${prefix} why: `) || first.text.slice(`${prefix} why: `.length).trim() === '') {
    violations.push(`${relPath}:${first.line}: non-directive comment must start with '${prefix} why: <reason>'`);
    return false;
  }
  if (items.length > MAX_WHY_LINES) {
    violations.push(`${relPath}:${first.line}: why-comment has ${items.length} lines; maximum is ${MAX_WHY_LINES}`);
    return false;
  }
  let valid = true;
  for (const item of items.slice(1)) {
    if (item.text.startsWith(`${prefix} why:`)) {
      violations.push(`${relPath}:${item.line}: split separate why-comments with a blank line`);
      valid = false;
      continue;
    }
    if (!item.text.startsWith(`${prefix} `) || item.text.slice(`${prefix} `.length).trim() === '') {
      violations.push(`${relPath}:${item.line}: why-comment continuation line must start with '${prefix} ' and have text`);
      valid = false;
    }
  }
  return valid;
}

export function checkSource(relPath, source) {
  const starts = lineOffsets(source);
  const comments = extractComments(relPath, source);
  const groups = groupComments(source, starts, comments);
  const testFile = isTestPath(relPath);
  const violations = [];
  let whyCount = 0;

  for (const g of groups) {
    const allDirective = g.items.every((item) => item.isDirective);
    if (allDirective) continue;
    const hasDirective = g.items.some((item) => item.isDirective);
    if (hasDirective) {
      violations.push(`${relPath}:${g.startLine}: do not mix directives with non-directive comments`);
      continue;
    }
    if (testFile) {
      violations.push(`${relPath}:${g.startLine}: tests must not carry non-directive comments`);
      continue;
    }
    if (g.kind === 'html') {
      violations.push(`${relPath}:${g.startLine}: non-directive HTML comments are forbidden`);
      continue;
    }
    if (g.kind === 'css') {
      const text = g.items[0].text;
      const lines = text.split('\n');
      if (!text.startsWith('/* why: ') || !text.endsWith('*/') || text.slice(8, -2).trim() === '') {
        violations.push(`${relPath}:${g.startLine}: CSS comment must use '/* why: <reason> */'`);
      } else if (lines.length > MAX_WHY_LINES) {
        violations.push(`${relPath}:${g.startLine}: why-comment has ${lines.length} lines; maximum is ${MAX_WHY_LINES}`);
      } else {
        whyCount++;
      }
      continue;
    }
    if (g.kind === 'script') {
      if (g.items[0].text.startsWith('/*')) {
        violations.push(`${relPath}:${g.startLine}: block and JSDoc comments are forbidden; use '// why: <reason>'`);
        continue;
      }
      if (validateWhyLines(relPath, g.items, '//', violations)) whyCount++;
      continue;
    }
    if (g.kind === 'shell') {
      if (validateWhyLines(relPath, g.items, '#', violations)) whyCount++;
    }
  }

  return { violations, whyCount };
}

function collectFiles(dir, base, out) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    const rel = base ? `${base}/${entry.name}` : entry.name;
    if (entry.isDirectory()) {
      if (SKIP_DIR_NAMES.has(entry.name) || SKIP_REL_PATHS.has(rel)) continue;
      collectFiles(full, rel, out);
      continue;
    }
    if (entry.isFile() && CHECKED_EXTS.has(extname(entry.name))) out.push(rel);
  }
}

export function checkRepo(rootDir = root, limits = {}) {
  const maxWhy = limits.maxWhyComments ?? MAX_WHY_COMMENTS;
  const maxPerFile = limits.maxWhyPerFile ?? MAX_WHY_PER_FILE;
  const files = [];
  collectFiles(rootDir, '', files);
  files.sort();
  const violations = [];
  let totalWhy = 0;

  for (const rel of files) {
    const src = readFileSync(join(rootDir, rel), 'utf8');
    const res = checkSource(rel, src);
    violations.push(...res.violations);
    totalWhy += res.whyCount;
    if (res.whyCount > maxPerFile) {
      violations.push(`${rel}: has ${res.whyCount} why-comments; maximum per file is ${maxPerFile}`);
    }
  }
  if (totalWhy > maxWhy) {
    violations.push(`repo has ${totalWhy} web/script why-comments, exceeding ratchet ceiling ${maxWhy}`);
  }
  return { violations, totalWhy, maxWhy, filesChecked: files.length };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const result = checkRepo(root);
  if (result.violations.length > 0) {
    for (const v of result.violations) console.error(v);
    process.exit(1);
  }
  console.log(`comments ok (${result.totalWhy}/${result.maxWhy} why-comments across ${result.filesChecked} files)`);
}
