export function reviewRounds(due: number): number[] {
  if (due <= 0) return [];
  return [...new Set([5, 10, 20].map(size => Math.min(size, due)))];
}

export function timedReviews(due: number, seconds = 0): number[] {
  if (seconds <= 0 || due <= 0) return [];
  return [...new Set([5, 10, 20].map(minutes => Math.min(due, Math.floor(minutes * 60 / seconds))))];
}
