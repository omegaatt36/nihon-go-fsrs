
const KEY = 'nihongo_oauth_resume';
const CONSENT = '/oauth/authorize?';

export function rememberOAuthResume(search: string): void {
  const target = new URLSearchParams(search).get('resume');
  if (!target || !target.startsWith(CONSENT)) return;
  try {
    sessionStorage.setItem(KEY, target);
  } catch {
  }
}

export function takeOAuthResume(): string | undefined {
  try {
    const target = sessionStorage.getItem(KEY);
    sessionStorage.removeItem(KEY);
    return target?.startsWith(CONSENT) ? target : undefined;
  } catch {
    return undefined;
  }
}
