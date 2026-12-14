import { execFileSync } from 'node:child_process';

// Include nested, dot and underscore files, plus files not yet tracked by git.
export function verifyFrontend(cwd = process.cwd(), path = 'internal/app/webapp/frontend') {
  execFileSync('git', ['diff', '--exit-code', '--', path], { cwd, stdio: 'pipe' });
  const extra = execFileSync('git', ['ls-files', '--others', '--exclude-standard', '--', path], { cwd, encoding: 'utf8' });
  if (extra.trim()) throw new Error(`Untracked frontend output:\n${extra}`);
}

if (process.argv[1] && import.meta.url === new URL(process.argv[1], 'file:').href) {
  try { verifyFrontend(); } catch (error) {
    process.stderr.write('Frontend output differs from committed assets. Run task frontend and commit the entire output directory.\n');
    if (error.stdout) process.stderr.write(error.stdout);
    if (error.message) process.stderr.write(`${error.message}\n`);
    process.exitCode = 1;
  }
}
