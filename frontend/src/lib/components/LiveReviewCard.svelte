<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api, userMessage } from '../api';
  import { app } from '../controller.svelte';
  import type { MessageKey } from '../i18n';
  import type { LiveTurn } from '../live';
  import type { LiveReview } from '../models';

  // What the coach's quiz in one finished conversation would write to the
  // schedule. Nothing is written until the learner confirms the ticked items.
  let { sessionId, turns }: { sessionId: number; turns: LiveTurn[] } = $props();
  let review = $state<LiveReview | null>(null);
  let chosen = $state<Record<number, boolean>>({});
  let loading = $state(false);
  let applying = $state(false);
  let error = $state('');
  let disposed = false;
  const writable = $derived(review?.Items.filter((item) => item.Writes) ?? []);
  const appliedCount = $derived(review?.Items.filter((item) => item.Applied).length ?? 0);
  const canApply = $derived(Boolean(review && !review.Applied && !review.Expired && writable.length));
  onDestroy(() => { disposed = true; });

  function jsonBody(body: object): Blob {
    return new Blob([JSON.stringify(body)], { type: 'application/json' });
  }

  async function send(path: string, body: object): Promise<void> {
    error = '';
    try {
      const response = await api(path, jsonBody(body));
      if (disposed) return;
      if (response.view !== 'live_review') throw new Error('unexpected live review');
      review = response.data;
      chosen = Object.fromEntries(review.Items.filter((item) => item.Writes).map((item) => [item.Index, chosen[item.Index] ?? true]));
    } catch (err) {
      if (!disposed) error = userMessage(err, app.locale);
    }
  }

  async function load(): Promise<void> {
    if (loading) return;
    loading = true;
    await send('/ui/api/live-review', { session_id: sessionId, turns });
    if (!disposed) loading = false;
  }

  async function apply(): Promise<void> {
    if (applying || !canApply) return;
    applying = true;
    const items = writable.filter((item) => chosen[item.Index]).map((item) => item.Index);
    await send('/ui/api/live-review/apply', { session_id: sessionId, items });
    if (!disposed) applying = false;
  }

  onMount(load);
</script>

<section class="card live-review" aria-live="polite" aria-busy={loading || applying}>
  <h3 class="section-title">{app.t('liveReview.title')}</h3>
  {#if loading}
    <p class="hint">{app.t('liveReview.loading')}</p>
  {:else if review}
    {#if review.Expired && !review.Applied}
      <p class="hint">{app.t('liveReview.expired')}</p>
    {:else if !review.Items.length}
      <p class="hint">{app.t('liveReview.none')}</p>
    {:else if !review.Applied}
      <p class="hint">{app.t('liveReview.intro')}</p>
    {/if}
    {#if review.Items.length}
      <ul class="live-review-items">
        {#each review.Items as item (item.Index)}
          <li class:muted={!item.Writes}>
            <label>
              {#if item.Writes && !review.Applied && !review.Expired}
                <input type="checkbox" bind:checked={chosen[item.Index]} disabled={applying} />
              {/if}
              <span class="live-review-word">
                <strong lang="ja">{item.Text}</strong>
                <span class="hint">{item.Meaning} · {item.ToMeaning ? app.t('liveReview.toMeaning') : app.t('liveReview.toJapanese')}</span>
              </span>
              <span class="live-review-outcome" class:good={item.Writes && item.Correct} class:bad={item.Writes && !item.Correct}>{app.t(`liveReview.outcome.${item.Outcome}` as MessageKey)}</span>
            </label>
            {#if item.LearnerSaid}<p class="hint" lang="ja">{app.t('liveReview.said', { text: item.LearnerSaid })}</p>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if review.Applied}
      <p class="notice good">{appliedCount ? app.t('liveReview.applied', { count: appliedCount }) : app.t('liveReview.appliedNone')}</p>
    {:else if canApply}
      <p class="hint">{app.t('liveReview.note')}</p>
      <button type="button" class="btn primary block" disabled={applying} onclick={apply}>{applying ? app.t('liveReview.applying') : app.t('liveReview.apply')}</button>
    {/if}
  {/if}
  {#if error}
    <p class="notice bad" role="alert">{error}</p>
    {#if !review}<button type="button" class="btn block" onclick={load}>{app.t('liveReview.retry')}</button>{/if}
  {/if}
</section>

<style>
  .live-review { margin-top: var(--space-4); }
  .live-review-items { list-style: none; padding: 0; margin: var(--space-3) 0; display: grid; gap: var(--space-2); }
  .live-review-items li { border-top: 1px solid var(--line); padding-top: var(--space-2); }
  .live-review-items li:first-child { border-top: 0; padding-top: 0; }
  .live-review-items label { display: flex; align-items: flex-start; gap: var(--space-2); }
  .live-review-items input { margin-top: var(--space-1); }
  .live-review-word { flex: 1; display: grid; gap: var(--space-1); overflow-wrap: anywhere; }
  .live-review-outcome { white-space: nowrap; font-size: .9em; }
  .live-review-outcome.good { color: var(--good); }
  .live-review-outcome.bad { color: var(--bad); }
</style>
