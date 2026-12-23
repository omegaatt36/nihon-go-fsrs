export interface AuthState { loggedIn: boolean; view: string }
export function initialAuth(config: { HasSession?: boolean; DevMode?: boolean }): AuthState {
  const loggedIn = !!config.HasSession;
  return { loggedIn, view: loggedIn ? 'loading' : 'login' };
}
export function authResponse(status: number, current: AuthState): AuthState {
  return status === 401 ? { loggedIn: false, view: 'login' } : current;
}

// deviceTimezone is the browser's IANA zone, or '' when the runtime hides it.
export function deviceTimezone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone ?? '';
  } catch {
    return '';
  }
}

// embeddedHeader tells a server about to set the session cookie that the app
// runs in another site's frame, as in Telegram Web.
export function embeddedHeader(embedded = typeof window !== 'undefined' && window.self !== window.top): Record<string, string> {
  return embedded ? { 'X-Nihongo-Embedded': '1' } : {};
}

// signInHeaders adds the device zone so a new learner's day starts at their midnight.
export function signInHeaders(headers: Record<string, string>, zone = deviceTimezone(), embedded?: boolean): Record<string, string> {
  headers = { ...headers, ...embeddedHeader(embedded) };
  return zone ? { ...headers, 'X-Nihongo-Timezone': zone } : headers;
}

const signInErrors = {
  cancelled: 'error.external.cancelled',
  unlinked: 'error.external.unlinked',
  not_allowed: 'error.external.notAllowed',
  failed: 'error.external.failed',
  requested: 'login.join.requested',
  pending: 'login.join.pending',
  declined: 'login.join.declined',
  busy: 'login.join.busy',
} as const;

/**
 * Why the outside provider did not sign the learner in, or what became of their
 * request to join, as the server puts it in the address. Taken out of the
 * address so that a reload does not repeat it.
 */
export function takeSignInOutcome(): (typeof signInErrors)[keyof typeof signInErrors] | undefined {
  const url = new URL(location.href);
  const reason = url.searchParams.get('sign_in');
  if (reason === null) return undefined;
  url.searchParams.delete('sign_in');
  history.replaceState(history.state, '', url);
  return Object.hasOwn(signInErrors, reason) ? signInErrors[reason as keyof typeof signInErrors] : signInErrors.failed;
}

export type JoinOutcome = Extract<(typeof signInErrors)[keyof typeof signInErrors], `login.join.${string}`>;

export function isJoinOutcome(outcome: string): outcome is JoinOutcome {
  return outcome.startsWith('login.join.');
}
