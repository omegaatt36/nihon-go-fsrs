export interface Miss { kind: string; key: string; direction: string }

function cardKey(miss: Miss): string {
  return JSON.stringify([miss.kind, miss.key, miss.direction]);
}

export class Session {
  total = 0;
  correct = 0;
  streak = 0;
  misses = new Map<string, Miss>();
  private answers = 0;
  private queue: { miss: Miss; after: number }[] = [];
  private retried = new Set<string>();

  get pendingRetries(): number { return this.queue.length; }

  hasRetry(miss: Miss): boolean {
    return this.queue.some((entry) => cardKey(entry.miss) === cardKey(miss));
  }

  record(correct: boolean, miss: Miss, retry = false): void {
    this.answers++;
    // Retries reinforce a first attempt; they must not inflate round accuracy.
    if (retry) return;
    this.total++;
    if (correct) {
      this.correct++;
      this.streak++;
    } else {
      this.streak = 0;
      if (!miss.key) return;
      const key = cardKey(miss);
      this.misses.set(key, miss);
      if (!this.retried.has(key) && !this.queue.some((entry) => cardKey(entry.miss) === key)) {
        this.queue.push({ miss, after: this.answers + 3 });
      }
    }
  }

  nextRetry(drain = false): Miss | undefined {
    if (!this.queue.length || (!drain && this.queue[0].after > this.answers)) return;
    const miss = this.queue.shift()!.miss;
    this.retried.add(cardKey(miss));
    return miss;
  }

  restoreRetry(miss: Miss): void {
    this.retried.delete(cardKey(miss));
    this.queue.unshift({ miss, after: this.answers });
  }
}
