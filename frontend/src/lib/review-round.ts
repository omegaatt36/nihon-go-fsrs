export function reviewRounds(due: number): number[] {
  if (due <= 0) return [];
  return [...new Set([5, 10, 20].map(size => Math.min(size, due)))];
}
