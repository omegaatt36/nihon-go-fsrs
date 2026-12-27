<script lang="ts">
  import { app } from '../controller.svelte';
  import OnyomiSound from '../components/OnyomiSound.svelte';
  import OnyomiTally from '../components/OnyomiTally.svelte';
  import type { OnyomiExample, OnyomiRulesData } from '../models';

  let { data }: { data: OnyomiRulesData } = $props();

  const rules = $derived(data.Rules ?? []);
  // Each question of a rule asks another kanji.
  const practiceRound = 3;
  function practise(rule: string) {
    return app.start(`/ui/quiz?kind=onyomi&focus=${encodeURIComponent(rule)}`, 'push', practiceRound);
  }
</script>

{#snippet kanji(list: OnyomiExample[])}
  <ul class="kanji">
    {#each list as example}
      <li><strong lang="ja">{example.Char} {example.Reading}</strong> <small class="muted"><OnyomiSound sound={example} /></small></li>
    {/each}
  </ul>
{/snippet}

<h2>{app.t('onyomi.title')}</h2>
<p class="muted">{app.t('onyomi.intro')}</p>
{#if data.Tally.Before + data.Tally.After}
  <section class="card">
    <h3>{app.t('onyomi.tally.title')}</h3>
    <OnyomiTally tally={data.Tally} />
    <p class="hint">{app.t('onyomi.tally.hint')}</p>
  </section>
{/if}

{#each rules as rule (rule.ID)}
  <details class="card rule">
    <summary>
      <span class="sound">{rule.Started ? `${rule.From} → ${rule.To}` : rule.From}</span>
      {#if rule.Learned}<span class="chip good">{app.t('onyomi.learned')}</span>{:else if rule.Started}<span class="chip">{app.t('onyomi.started')}</span>{/if}
    </summary>
    {#if rule.Started}
      <p>{rule.Text}</p>
      <p class="hint">{app.t('onyomi.holds', { holds: rule.Holds, total: rule.Total })}</p>
      {#if rule.Examples?.length}{@render kanji(rule.Examples)}{/if}
      {#if rule.Exceptions?.length}
        <p class="label">{app.t('onyomi.exceptions')}</p>
        {@render kanji(rule.Exceptions)}
      {/if}
      <OnyomiTally tally={rule.Tally} />
      <button class="btn block" disabled={app.pending} onclick={() => practise(rule.ID)}>{app.t('onyomi.practise')}</button>
    {:else}
      <p>{app.t('onyomi.guessFirst')}</p>
      <button class="btn block" disabled={app.pending} onclick={() => practise(rule.ID)}>{app.t('onyomi.start')}</button>
    {/if}
  </details>
{/each}

<style>
  .rule summary { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-1) var(--space-2); cursor: pointer; }
  .rule summary .chip { margin-left: auto; }
  .rule .btn { margin-top: var(--space-3); }
  .sound { font-weight: 700; }
  .kanji { list-style: none; padding: 0; margin: var(--space-1) 0 var(--space-2); display: grid; gap: var(--space-1); }
</style>
