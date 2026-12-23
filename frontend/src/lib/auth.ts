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
