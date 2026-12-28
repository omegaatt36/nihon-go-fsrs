import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { checkRepo, checkSource } from './check-comments.mjs';

test('ignores comment-like text inside strings and regexes', () => {
  const src = [
    "const url = 'https://example.com//a /* not a comment */';",
    'const re = /https:\\/\\/foo\\/bar/;',
    'export const ok = url + re.source;',
  ].join('\n');
  assert.deepEqual(checkSource('frontend/src/lib/sample.ts', src), { violations: [], whyCount: 0 });
});

test('allows machine directives without counting them toward budget', () => {
  assert.deepEqual(
    checkSource('frontend/src/lib/a.ts', '// @ts-expect-error legacy\nconst x = 1;\n/* @vite-ignore */\nimport(x);\n'),
    { violations: [], whyCount: 0 },
  );
  assert.deepEqual(
    checkSource(
      'frontend/src/lib/A.svelte',
      '<script lang="ts">\n// svelte-ignore state_referenced_locally -- rebuilt per article\nlet x = 1;\n</script>\n<!-- svelte-ignore a11y_autofocus -->\n<input autofocus />\n',
    ),
    { violations: [], whyCount: 0 },
  );
  assert.deepEqual(
    checkSource('scripts/run.sh', '#!/bin/sh\necho "$#"\n'),
    { violations: [], whyCount: 0 },
  );
});

test('rejects prose dressed up as a directive', () => {
  const story = 'a long story '.repeat(10).trim();
  const cases = [
    ['frontend/src/lib/a.ts', `// @ts-ignore ${story}\nconst x = 1;\n`],
    ['frontend/src/lib/a.ts', '// @ts-ignoring this for now\nconst x = 1;\n'],
    ['frontend/src/lib/a.ts', '/// <reference to an old ticket\nconst x = 1;\n'],
    ['frontend/src/lib/A.svelte', `<!-- svelte-ignore a11y_autofocus -- ${story} -->\n<input autofocus />\n`],
    ['frontend/src/lib/A.svelte', '<!-- svelte-ignore this page is old -->\n<input />\n'],
  ];
  for (const [file, src] of cases) {
    const res = checkSource(file, src);
    assert.equal(res.violations.length, 1, `expected one violation for ${JSON.stringify(src)}`);
  }
});

test('accepts valid why-comments up to three lines and counts them', () => {
  const ts = '// why: first line\n// second line\n// third line\nexport const x = 1;\n';
  assert.deepEqual(checkSource('frontend/src/lib/a.ts', ts), { violations: [], whyCount: 1 });

  const css = '.x { /* why: below 16px iOS zooms on focus */ font-size: 16px; }\n';
  assert.deepEqual(checkSource('frontend/src/lib/style.css', css), { violations: [], whyCount: 1 });

  const svelte = '<style>\n/* why: keep spacing\nfor ruby */\n.x { color: red; }\n</style>\n';
  assert.deepEqual(checkSource('frontend/src/lib/A.svelte', svelte), { violations: [], whyCount: 1 });

  const sh = '#!/bin/sh\n# why: exit early if build fails\nset -eu\n';
  assert.deepEqual(checkSource('scripts/a.sh', sh), { violations: [], whyCount: 1 });
});

test('rejects ordinary, block, JSDoc, HTML, empty, and overlong comments', () => {
  const cases = [
    ['frontend/src/lib/a.ts', '// normal comment\nexport const x = 1;\n'],
    ['frontend/src/lib/a.ts', '/** jsdoc */\nexport const x = 1;\n'],
    ['frontend/src/lib/a.ts', '/* block */\nexport const x = 1;\n'],
    ['frontend/src/lib/a.ts', '// why:   \nexport const x = 1;\n'],
    ['frontend/src/lib/a.ts', '// why: one\n// two\n// three\n// four\nexport const x = 1;\n'],
    ['frontend/src/lib/a.ts', '// why: one\n// why: two\nexport const x = 1;\n'],
    ['frontend/src/lib/A.svelte', '<!-- html comment -->\n<div>hi</div>\n'],
    ['frontend/src/lib/style.css', '/* section banner */\n.x {}\n'],
    ['scripts/a.sh', '#!/bin/sh\n# normal shell comment\necho ok\n'],
    ['scripts/a.sh', '#!/bin/sh\n# why: \necho ok\n'],
  ];
  for (const [file, src] of cases) {
    const res = checkSource(file, src);
    assert.ok(res.violations.length > 0, `expected violation for ${file}: ${JSON.stringify(src)}`);
  }
});

test('rejects all non-directive comments in test files', () => {
  assert.ok(checkSource('scripts/foo.test.mjs', '// why: even why is rejected\n').violations.length > 0);
  assert.ok(checkSource('frontend/tests/foo.mjs', '// why: helper under tests\n').violations.length > 0);
  assert.deepEqual(checkSource('scripts/foo.test.mjs', '// @ts-expect-error test\nconst x = 1;\n'), { violations: [], whyCount: 0 });
});

test('rejects mixed directive and non-directive comment groups', () => {
  const res = checkSource('frontend/src/lib/a.ts', '// @ts-expect-error\n// ordinary\nconst x = 1;\n');
  assert.ok(res.violations.length > 0);
});

test('checks every file git would commit and no other', () => {
  const dir = mkdtempSync(join(tmpdir(), 'comments-check-'));
  try {
    execFileSync('git', ['init', '-q', dir]);
    writeFileSync(join(dir, '.gitignore'), 'tmp\n');
    for (const folder of ['tools/build', 'tmp', 'internal/app/webapp/frontend']) {
      mkdirSync(join(dir, folder), { recursive: true });
      writeFileSync(join(dir, folder, 'a.js'), '// ordinary\n');
    }
    assert.deepEqual(
      checkRepo(dir).violations.map((v) => v.split(':')[0]),
      ['tools/build/a.js'],
    );
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('enforces global and per-file why-comment budgets', () => {
  const dir = mkdtempSync(join(tmpdir(), 'comments-check-'));
  try {
    execFileSync('git', ['init', '-q', dir]);
    mkdirSync(join(dir, 'a'), { recursive: true });
    writeFileSync(
      join(dir, 'a/one.ts'),
      [
        '// why: one',
        '',
        '// why: two',
        '',
        '// why: three',
        '',
        '// why: four',
        '',
        '// why: five',
        'export const x = 1;',
      ].join('\n'),
    );
    const res = checkRepo(dir, { maxWhyComments: 4, maxWhyPerFile: 4 });
    assert.equal(res.totalWhy, 5);
    assert.ok(res.violations.some((v) => v.includes('maximum per file is 4')));
    assert.ok(res.violations.some((v) => v.includes('exceeding ratchet ceiling 4')));
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
