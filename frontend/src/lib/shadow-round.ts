export type Rating = 'again' | 'hard' | 'good';
export interface Round {
  queue: number[];
  ratings: (Rating | null)[];
}

export function startRound(count: number, first: number): Round {
  return {
    queue: Array.from({ length: count }, (_, i) => (first + i) % count),
    ratings: Array(count).fill(null),
  };
}

export function rateSentence(round: Round, rating: Rating): Round {
  const [current, ...queue] = round.queue;
  if (current === undefined) return round;
  const ratings = round.ratings.slice();
  ratings[current] = rating;
  return { queue, ratings };
}

export function difficult(round: Round): number[] {
  return round.ratings.flatMap((rating, i) => rating && rating !== 'good' ? [i] : []);
}
