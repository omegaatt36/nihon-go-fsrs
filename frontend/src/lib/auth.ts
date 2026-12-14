export interface AuthState { loggedIn: boolean; view: string }
export function initialAuth(config: { HasSession?: boolean; DevMode?: boolean }): AuthState {
  const loggedIn = !!config.HasSession;
  return { loggedIn, view: loggedIn ? 'loading' : 'login' };
}
export function authResponse(status: number, current: AuthState): AuthState {
  return status === 401 ? { loggedIn: false, view: 'login' } : current;
}
