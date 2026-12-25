import { formatMessage, type Locale } from './i18n.ts';
import type { Envelope } from './models.ts';

let apiLocale: Locale | '' = '';

export function setAPILocale(locale: Locale | ''): void {
  apiLocale = locale;
}

let roundTotal = 0;

/** The question count the server gave with the last response, for a fixed round such as a lesson check; 0 when it gave none. */
export function lastRoundTotal(): number {
  return roundTotal;
}

export function getAPILocale(): Locale | '' {
  return apiLocale;
}

export class APIError extends Error {
  status: number;
  envelope?: Envelope;
  userFacing?: boolean;
  constructor(status: number, message: string, envelope?: Envelope, userFacing?: boolean) {
    super(message);
    this.status = status;
    this.envelope = envelope;
    this.userFacing = userFacing;
  }
}

/**
 * How long to wait for a whole reply. The server ends its own slowest ones, which ask the AI,
 * after 30 seconds, so a longer wait means that the connection died without saying so.
 */
export const REPLY_LIMIT_MS = 35_000;

/** The wait for a question or a graded answer, which the server gives at once. */
export const PRACTICE_LIMIT_MS = 15_000;

export async function api(path: string, body?: URLSearchParams | Blob, headers?: HeadersInit, limit = REPLY_LIMIT_MS): Promise<Envelope> {
  const url = path.startsWith('/ui/api/') ? path : path.replace(/^\/ui\//, '/ui/api/');
  let requestHeaders = headers;
  if (apiLocale) {
    const merged = new Headers(headers);
    if (!merged.has('X-Nihongo-Locale')) merged.set('X-Nihongo-Locale', apiLocale);
    requestHeaders = merged;
  }
  const signal = AbortSignal.timeout(limit);
  const response = await fetch(url, { method: body ? 'POST' : 'GET', body, headers: requestHeaders, credentials: 'same-origin', signal });
  const total = Number(response.headers.get('X-Nihongo-Round-Total'));
  roundTotal = Number.isInteger(total) && total > 0 ? total : 0;
  const fallbackLocale: Locale = apiLocale || 'zh-TW';
  let payload: Envelope & { error?: string; user_facing?: boolean };
  try {
    payload = await response.json();
  } catch (err) {
    if (signal.aborted) throw err;
    throw new APIError(response.status, formatMessage(fallbackLocale, 'error.badJson'));
  }
  if (!response.ok) {
    // Rejected forms reply with their own screen, carrying the reason in one of these fields.
    const detail = (payload.data ?? {}) as { Error?: string; TriggerError?: string; StatusError?: string };
    const userFacing = payload.user_facing === true || Boolean(detail.Error || detail.TriggerError || detail.StatusError);
    const message = payload.error || detail.Error || detail.TriggerError || detail.StatusError || formatMessage(fallbackLocale, 'error.operationFailed');
    throw new APIError(response.status, message, payload.view ? payload : undefined, userFacing);
  }
  return payload;
}

export function userMessage(error: unknown, locale: Locale = 'zh-TW'): string {
  if (!(error instanceof APIError)) return formatMessage(locale, 'error.network');
  if (error.message === 'failed to save answer') return formatMessage(locale, 'error.unsavedAnswer');
  if (error.status === 401) return formatMessage(locale, 'error.auth.expired');
  if (error.status === 403) {
    if (error.userFacing || /[\u3400-\u9fff]/.test(error.message)) return error.message;
    return formatMessage(locale, 'error.forbidden');
  }
  if (error.userFacing || /[\u3400-\u9fff]/.test(error.message)) return error.message;
  if (error.status >= 500) return formatMessage(locale, 'error.server');
  if (error.status === 404) return formatMessage(locale, 'error.notFound');
  if (error.status === 429) return formatMessage(locale, 'error.rateLimit');
  return formatMessage(locale, 'error.badInput');
}
