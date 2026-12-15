import { normalizePrefs, normalizeSettings, type Prefs, type Settings } from './settings.ts';

export type SyncStatus = 'local' | 'saving' | 'saved' | 'failed';
export interface Preferences { settings: Settings; prefs: Prefs }

/** A single account owns the queue. Cancelling prevents stale completions from changing the next account. */
export class PreferenceSync {
  private account = '';
  private generation = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private request: AbortController | undefined;
  private pending: Preferences | undefined;
  private revision = 0;
  private busy = false;

  private status: (status: SyncStatus) => void;
  private send: typeof fetch;

  constructor(status: (status: SyncStatus) => void, send: typeof fetch = globalThis.fetch.bind(globalThis)) {
    this.status = status;
    this.send = send;
  }

  private key(): string { return `nihongo_pending_preferences_v1:${this.account}`; }

  attach(account: string): Preferences | undefined {
    this.detach();
    this.account = account;
    if (account) {
      try {
        const raw = localStorage.getItem(this.key());
        if (raw) {
          const data = JSON.parse(raw);
          this.pending = { settings: normalizeSettings(data.settings), prefs: normalizePrefs(data.prefs) };
        }
      } catch { /* Storage may be unavailable. */ }
    }
    this.status(this.pending ? 'failed' : account ? 'saved' : 'local');
    return this.pending;
  }

  detach(): void {
    this.generation++;
    clearTimeout(this.timer);
    this.request?.abort();
    this.request = undefined;
    this.pending = undefined;
    this.account = '';
    this.busy = false;
    this.status('local');
  }

  save(value: Preferences): void {
    if (!this.account) { this.status('local'); return; }
    this.pending = { settings: normalizeSettings(value.settings), prefs: normalizePrefs(value.prefs) };
    this.revision++;
    try { localStorage.setItem(this.key(), JSON.stringify(this.pending)); } catch { /* Keep the in-memory queue. */ }
    this.status('saving');
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.retry(), 200);
  }

  async retry(): Promise<void> {
    if (!this.pending || !this.account || this.busy) return;
    clearTimeout(this.timer);
    const generation = this.generation;
    const revision = this.revision;
    const value = this.pending;
    this.busy = true;
    this.status('saving');
    this.request = new AbortController();
    try {
      const response = await this.send('/ui/api/preferences', {
        method: 'POST', credentials: 'same-origin', signal: this.request.signal,
        headers: { 'Content-Type': 'application/json', 'X-Nihongo-Account': this.account }, body: JSON.stringify(value),
      });
      if (!response.ok) throw new Error(`preferences: ${response.status}`);
      if (generation !== this.generation) return;
      if (revision === this.revision) {
        this.pending = undefined;
        try { localStorage.removeItem(this.key()); } catch { /* Storage may be unavailable. */ }
        this.status('saved');
      }
    } catch {
      if (generation === this.generation) this.status('failed');
    } finally {
      if (generation === this.generation) {
        this.busy = false;
        this.request = undefined;
        if (revision !== this.revision) void this.retry();
      }
    }
  }
}
