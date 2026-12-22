<script lang="ts">
  import { app } from '../controller.svelte';
  import AudioButton from '../components/AudioButton.svelte';
  import type { GrammarListData } from '../models';

  let { data }: { data: GrammarListData } = $props();

  const points = $derived(data.Points ?? []);
  let query = $state('');
  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase();
    if (!q) return points;
    return points.filter((p) => [p.Pattern, p.Title, p.Meaning, p.Connection].some((text) => text.toLowerCase().includes(q)));
  });

  // A few questions of one point, each a different sentence when the pack has them.
  const practiceRound = 3;
  function practise(key: string) {
    return app.start(`/ui/quiz?kind=grammar&focus=${encodeURIComponent(key)}`, 'push', practiceRound);
  }
</script>

<h2>{app.t('grammar.title')}</h2>
<p class="muted">{app.t('grammar.progress', { learned: data.Learned, started: data.Started, total: points.length })}</p>
<label class="field">{app.t('grammar.search')}<input type="search" bind:value={query} placeholder={app.t('grammar.searchPlaceholder')} /></label>

{#each shown as point (point.Key)}
  <details class="card point">
    <summary>
      <span class="pattern" lang="ja">{point.Pattern}</span>
      <span class="title">{point.Title}</span>
      {#if point.Learned}<span class="chip good">{app.t('grammar.learned')}</span>{:else if point.Started}<span class="chip">{app.t('grammar.started')}</span>{/if}
    </summary>
    <p>{point.Meaning}</p>
    <p class="hint">{point.Connection}</p>
    {#each point.Examples ?? [] as example}
      <div class="example">
        <p lang="ja">{example.JA} <AudioButton audio={example.Audio} text={example.JA} /></p>
        {#if example.Meaning}<p class="muted">{example.Meaning}</p>{/if}
        {#if example.Tatoeba}<small class="muted">Tatoeba #{example.Tatoeba}</small>{/if}
      </div>
    {/each}
    {#if point.Drillable}
      <button class="btn block" disabled={app.pending} onclick={() => practise(point.Key)}>{app.t('grammar.practise')}</button>
    {:else}
      <p class="hint">{app.t('grammar.noSentences')}</p>
    {/if}
  </details>
{:else}
  <p class="muted">{app.t('grammar.empty')}</p>
{/each}

<style>
  .point summary { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-1) var(--space-2); cursor: pointer; }
  .pattern { font-weight: 700; }
  .title { color: var(--ink-2); }
  .point summary .chip { margin-left: auto; }
  .example { margin: var(--space-2) 0; }
  .example p { margin: 0; }
</style>
