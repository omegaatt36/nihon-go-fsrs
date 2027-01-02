<script lang="ts">
  import { app } from '../controller.svelte';
  import type { Question } from '../models';

  let { q }: { q: Question } = $props();

  let placed = $state<number[]>([]);
  const left = $derived(q.Options.map((_, index) => index).filter((index) => !placed.includes(index)));
  const locked = $derived(app.pending || app.answerToRetry !== null);

  function place(index: number): void {
    if (!locked) placed = [...placed, index];
  }

  function remove(at: number): void {
    if (!locked) placed = placed.filter((_, i) => i !== at);
  }
</script>

<section class="order">
  <div class="order-line" lang={app.targetLang} aria-label={app.t('order.lineAria')} aria-live="polite">
    {#each placed as index, at (index)}
      <button type="button" class="chunk placed" disabled={locked} aria-label={app.t('order.removeAria', { chunk: q.Options[index] })} onclick={() => remove(at)}>{q.Options[index]}</button>
    {:else}
      <span class="muted">{app.t('order.placeholder')}</span>
    {/each}
  </div>
  <div class="order-bank" lang={app.targetLang} role="group" aria-label={app.t('order.bankAria')}>
    {#each left as index (index)}
      <button type="button" class="chunk" disabled={locked} onclick={() => place(index)}>{q.Options[index]}</button>
    {/each}
  </div>
  <button class="btn primary block" disabled={locked || left.length > 0} onclick={() => app.answer(placed.map((index) => q.Options[index]).join(q.Joiner ?? ''))}>{app.t('order.submit')}</button>
  <button class="btn ghost block" disabled={locked || placed.length === 0} onclick={() => (placed = [])}>{app.t('order.clear')}</button>
  <button class="btn ghost block skip" disabled={locked} onclick={() => app.answer('')}>{app.t('quiz.dontKnow')}</button>
</section>
