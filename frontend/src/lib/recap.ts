
const PREFIX = 'nihongo_recap_v1:';

export function closedRecap(account: string): string {
  try {
    return localStorage.getItem(PREFIX + account) ?? '';
  } catch {
    return '';
  }
}

export function closeRecap(account: string, week: string): void {
  try {
    localStorage.setItem(PREFIX + account, week);
  } catch {
  }
}
