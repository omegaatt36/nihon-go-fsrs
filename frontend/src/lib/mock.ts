
export function splitBlank(prompt: string): { before: string; after: string } | null {
  const at = prompt.indexOf('◯');
  if (at < 0) return null;
  return { before: prompt.slice(0, at), after: prompt.slice(at + 1) };
}

export function formatClock(seconds: number): string {
  const total = Math.max(0, Math.floor(seconds));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = String(total % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`;
}

export function percentOf(part: number, total: number): number {
  return total > 0 ? Math.round((part / total) * 100) : 0;
}
