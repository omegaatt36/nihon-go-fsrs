export interface ReadingProgress { sentence: number; completed: boolean; ruby: boolean }

interface Storage { getItem(key: string): string | null; setItem(key: string, value: string): void }

function key(account: string, source: string, article: string): string {
  return `nihongo:reading:${account}:${source}:${article}`;
}

export function loadReadingProgress(storage: Storage, account: string, source: string, article: string, count: number): ReadingProgress {
  const fallback = { sentence: 0, completed: false, ruby: true };
  if (!account) return fallback;
  try {
    const value = JSON.parse(storage.getItem(key(account, source, article)) ?? 'null');
    if (!value || typeof value !== 'object') return fallback;
    return {
      sentence: Number.isInteger(value.sentence) ? Math.max(0, Math.min(value.sentence, Math.max(0, count - 1))) : 0,
      completed: value.completed === true,
      ruby: value.ruby !== false,
    };
  } catch { return fallback; }
}

/** Whether this device has the article marked as read. */
export function finishedReading(account: string, source: string, article: string): boolean {
  try { return loadReadingProgress(localStorage, account, source, article, 1).completed; }
  catch { return false; }
}

export function saveReadingProgress(storage: Storage, account: string, source: string, article: string, value: ReadingProgress): boolean {
  if (!account) return false;
  try { storage.setItem(key(account, source, article), JSON.stringify(value)); return true; }
  catch { return false; }
}
