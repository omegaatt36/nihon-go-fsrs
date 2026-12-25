import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { loadEnvelope } from './check-api-types.mjs';

test('an answer that breaks its type is named by field, and one that keeps it passes', () => {
  const dir = mkdtempSync(join(tmpdir(), 'nihongo-types-'));
  try {
    const file = join(dir, 'models.ts');
    writeFileSync(file, `
      type Kind = 'kana' | (string & {});
      interface Card { Kind: Kind; Due: number; Note?: string; Tags: string[] | null; Done: boolean; Byes: Record<string, number> }
      export type Envelope = { view: 'home'; data: { Cards: Card[]; Last: Card | null } } | { view: 'quiz' | 'drill'; data: { Options: string[] } } | { view: 'saved'; data: null };
    `);
    const check = loadEnvelope(file);
    const card = { Kind: 'capital', Due: 1, Tags: null, Done: true, Byes: { a: 1 }, Unread: 'fine' };
    const home = (change) => check({ view: 'home', data: { Cards: [{ ...card, ...change }], Last: null } });

    assert.deepEqual(home({}), []);
    assert.deepEqual(check({ view: 'drill', data: { Options: [] } }), []);
    assert.deepEqual(check({ view: 'saved', data: null }), []);

    assert.deepEqual(home({ Kind: 3 }), ['home.Cards[].Kind is 3, not Kind']);
    assert.deepEqual(home({ Due: undefined }), ['home.Cards[].Due is undefined, not number']);
    assert.deepEqual(home({ Note: null }), ['home.Cards[].Note is null, not string | undefined']);
    assert.deepEqual(home({ Tags: ['a', 1] }), ['home.Cards[].Tags[] is number, not string']);
    assert.deepEqual(home({ Byes: { a: '1' } }), ['home.Cards[].Byes{} is string, not number']);
    assert.deepEqual(check({ view: 'home', data: { Cards: [] } }), ['home.Last is missing']);
    assert.deepEqual(check({ view: 'home', data: { Cards: [], Last: { ...card, Done: 1 } } }), ['home.Last.Done is 1, not boolean']);
    assert.deepEqual(check({ view: 'quiz', data: { Options: null } }), ['quiz.Options is null, not string[]']);
    assert.deepEqual(check({ view: 'exam', data: {} }), ['exam is not a view of Envelope']);
  } finally { rmSync(dir, { recursive: true, force: true }); }
});
