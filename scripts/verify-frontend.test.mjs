import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { execFileSync } from 'node:child_process';
import { verifyFrontend } from './verify-frontend.mjs';

test('generated verification detects modified, removed and additional nested assets', () => {
 const cwd = mkdtempSync(join(tmpdir(), 'nihongo-output-'));
 const git = (...args) => execFileSync('git', args, { cwd, stdio: 'pipe' });
 try {
  git('init'); git('config', 'user.email', 'test@localhost'); git('config','user.name','test');
  mkdirSync(join(cwd,'output/_app'),{recursive:true});
  const asset = join(cwd,'output/_app/chunk.js');
  writeFileSync(asset,'original');git('add','.');git('commit','-m','fixture');
  assert.doesNotThrow(()=>verifyFrontend(cwd,'output'));
  writeFileSync(asset,'modified');assert.throws(()=>verifyFrontend(cwd,'output'));
  writeFileSync(asset,'original');rmSync(asset);assert.throws(()=>verifyFrontend(cwd,'output'));
  writeFileSync(asset,'original');writeFileSync(join(cwd,'output/_app/.extra'),'stale');
  assert.throws(()=>verifyFrontend(cwd,'output'),/Untracked/);
 } finally {rmSync(cwd,{recursive:true,force:true});}
});
