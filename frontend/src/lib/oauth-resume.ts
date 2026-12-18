// When an AI app asks to read a learner's progress, its consent page sends a
// signed-out learner here with ?resume=<consent URL>. The URL is kept for
// this tab so that signing in returns to the consent page instead of home.

const KEY = 'nihongo_oauth_resume';
const CONSENT = '/oauth/authorize?';

/** Keeps the consent page named by ?resume= in search, if it is one. */
export function rememberOAuthResume(search: string): void {
  const target = new URLSearchParams(search).get('resume');
  if (!target || !target.startsWith(CONSENT)) return;
  try {
    sessionStorage.setItem(KEY, target);
  } catch {
    // Storage may be disabled; the learner then lands on home after signing in.
  }
}

/** Returns and forgets the consent page to go back to, if any. */
export function takeOAuthResume(): string | undefined {
  try {
    const target = sessionStorage.getItem(KEY);
    sessionStorage.removeItem(KEY);
    return target?.startsWith(CONSENT) ? target : undefined;
  } catch {
    return undefined;
  }
}
