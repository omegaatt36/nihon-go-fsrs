<script lang="ts">
  import { onDestroy, onMount, tick } from 'svelte';
  import { APIError, api, userMessage } from '../api';
  import Shadowing from '../components/Shadowing.svelte';
  import { app } from '../controller.svelte';
  import type { ShadowData } from '../models';
  import { difficult, rateSentence, startRound, type Rating, type Round } from '../shadow-round';

  let { data }: { data: ShadowData } = $props();
  const sentences = $derived(data.Sentences);
  // svelte-ignore state_referenced_locally -- the page is built anew for another list of sentences
  let round = $state(startRound(data.Sentences.length, 0));
  let turn = $state(0);
  let pending = $state<{ rating: Rating; id: string } | null>(null);
  let saving = $state(false);
  let failed = $state('');
  let stale = $state(false);
  let disposed = false;
  const current = $derived(round.queue[0]);
  const retry = $derived(difficult(round));

  async function advance(next: Round): Promise<void> {
    round = next;
    turn++;
    await tick();
    if (!disposed) playCurrent();
  }

  function playCurrent(): void {
    const sentence = sentences[round.queue[0]];
    if (sentence) app.play(sentence.Audio, sentence.Text);
  }

  async function rate(rating: Rating): Promise<void> {
    if (saving || stale) return;
    pending ??= { rating, id: crypto.randomUUID() };
    saving = true;
    failed = '';
    try {
      const reply = await api('/ui/shadow', new URLSearchParams({ sentence: sentences[current].Text, rating: pending.rating, attempt: pending.id }));
      if (reply.view !== 'shadow_saved') throw new Error('unexpected shadow response');
    } catch (err) {
      if (disposed) return;
      if (err instanceof APIError && err.status === 409) stale = true;
      else failed = userMessage(err, app.locale);
      return;
    } finally { saving = false; }
    if (disposed) return;
    const saved = pending.rating;
    pending = null;
    await advance(rateSentence(round, saved));
  }

  onMount(playCurrent);
  onDestroy(() => { disposed = true; });
</script>

<h2>{data.Title || app.t('shadowing.title')}</h2>
{#if !sentences.length}
  <section class="center">
    <p>{app.t('shadowing.empty')}</p>
    <button class="btn primary" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('app.goHome')}</button>
  </section>
{:else if current === undefined}
  <section class="card done">
    <h3>{app.t('shadowing.done')}</h3>
    {#each ['good', 'hard', 'again'] as grade}
      <p>{app.t(`shadowing.${grade as Rating}`)} · {round.ratings.filter((r) => r === grade).length}</p>
    {/each}
    {#each retry as i}<p lang={app.targetLang}>{sentences[i].Text}</p>{/each}
    <button class="btn primary block" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('home.day.title')}</button>
    {#if retry.length}<button class="btn block" onclick={() => advance({ ...round, queue: retry })}>{app.t('shadowing.repeat', { n: retry.length })}</button>{/if}
  </section>
{:else}
  <p class="hint">{app.t('shadowing.schedule')}</p>
  <p role="status">{app.t('shadowing.progress', { n: round.queue.length })}</p>
  {#key turn}
    <Shadowing audio={sentences[current].Audio} text={sentences[current].Text} rate={pending ? undefined : rate} />
  {/key}
  <p class="hint">{sentences[current].Meaning}</p>
  {#if saving}<p role="status">{app.t('shadowing.saving')}</p>{/if}
  {#if stale}
    <p class="notice bad" role="alert">{app.t('shadowing.staleSentence')}</p>
    <button class="btn" disabled={app.pending} onclick={() => app.go('/ui/shadow')}>{app.t('shadowing.reload')}</button>
  {:else if failed}
    <p class="notice bad" role="alert">{failed}</p>
    <button class="btn" onclick={() => pending && rate(pending.rating)}>{app.t('shadowing.retryGrade')}</button>
  {/if}
{/if}

<style>
  .done { display: grid; gap: var(--space-3); }
  .done h3, .done p { margin: 0; }
</style>
