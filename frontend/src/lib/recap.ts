// The week whose recap the learner closed is kept in this browser per account,
// so the card stays closed across visits until the next week brings a new one.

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
    // WebViews may disable storage; the card then stays closed for this visit only.
  }
}
