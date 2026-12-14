import type { Envelope } from './models.ts';
export class APIError extends Error {
  status: number;
  envelope?: Envelope;
  constructor(status: number, message: string, envelope?: Envelope) { super(message); this.status = status; this.envelope = envelope; }
}
export async function api(path: string, body?: URLSearchParams | Blob, headers?: HeadersInit): Promise<Envelope> {
  const url = path.startsWith('/ui/api/') ? path : path.replace(/^\/ui\//, '/ui/api/');
  const response = await fetch(url, { method: body ? 'POST' : 'GET', body, headers, credentials: 'same-origin' });
  let payload: Envelope & {error?: string};
  try { payload = await response.json(); }
  catch { throw new APIError(response.status, '伺服器回應格式錯誤，請再試一次。'); }
  if (!response.ok) {
    // Rejected forms reply with their own screen, carrying the reason in one of these fields.
    const detail = (payload.data ?? {}) as { Error?: string; TriggerError?: string; StatusError?: string };
    const message = payload.error || detail.Error || detail.TriggerError || detail.StatusError || '操作失敗，請再試一次。';
    throw new APIError(response.status, message, payload.view ? payload : undefined);
  }
  return payload;
}
export function userMessage(error: unknown): string {
  if (!(error instanceof APIError)) return '連線發生錯誤，請再試一次。';
  if (error.message === 'failed to save answer') return '答案尚未儲存，請重試送出。';
  if (error.status === 401) return '登入已過期，請重新登入。';
  if (error.status === 403) return '無法使用此功能。';
  if (/[\u3400-\u9fff]/.test(error.message)) return error.message;
  if (error.status >= 500) return '伺服器發生錯誤，請稍後再試。';
  if (error.status === 404) return '找不到指定的資料或頁面。';
  if (error.status === 429) return '操作過於頻繁，請稍後再試。';
  return '資料格式有誤，請檢查後再試。';
}
