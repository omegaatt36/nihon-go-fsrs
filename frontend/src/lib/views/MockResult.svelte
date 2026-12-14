<script lang="ts">
  import { app } from '../controller.svelte';
  import Gloss from '../components/Gloss.svelte';
  import type { MockResultData } from '../models';
  import { formatClock, percentOf, splitBlank } from '../mock.ts';

  let { data }: { data: MockResultData } = $props();

  const percent = $derived(percentOf(data.Correct, data.Total));
  const missed = $derived(data.Missed ?? []);
</script>

<section class="summary">
  <h2>{app.t('mock.result.title')}</h2>
  <div class="score-ring" style:--p="{percent}">
    <div><strong>{data.Correct}</strong><span>/ {data.Total}</span></div>
  </div>
  <p class="center">{app.t('mock.result.score', { correct: data.Correct, total: data.Total, percent })}</p>
  {#if data.Seconds > 0}<p class="center hint">{app.t('mock.result.time', { time: formatClock(data.Seconds) })}</p>{/if}

  <div class="list">
    {#each data.Sections ?? [] as section}
      <div class="mock-score">
        <span>{app.t(`mock.section.${section.Section}`)}</span>
        <span class="bar thin" aria-hidden="true"><span style:width="{percentOf(section.Correct, section.Total)}%"></span></span>
        <small>{section.Correct}/{section.Total}</small>
      </div>
    {/each}
  </div>
  <p class="hint">{app.t('mock.disclaimer')}</p>

  <h3 class="section-title">{app.t('mock.result.missed')}</h3>
  {#if missed.length === 0}
    <p class="center">{app.t('mock.result.allRight')}</p>
  {:else}
    <div class="list">
      {#each missed as miss}
        {@const sentence = splitBlank(miss.Prompt)}
        <article class="card mock-miss">
          <p class="hint">{app.t(`mock.section.${miss.Section}`)}</p>
          <p class="mock-miss-prompt" lang="ja">
            {#if sentence}{sentence.before}<span class="blank filled">{miss.Answer}</span>{sentence.after}{:else}{miss.Prompt}{/if}
          </p>
          <p><span class="label">{app.t('mock.result.yourChoice')}</span> <span lang="ja">{miss.Choice || app.t('mock.result.noChoice')}</span></p>
          <p><span class="label">{app.t('mock.result.answer')}</span> <strong lang="ja">{miss.Answer}</strong></p>
          {#if miss.Spelling || miss.Reading}
            <p class="hint"><span lang="ja">{miss.Spelling}{#if miss.Reading && miss.Reading !== miss.Spelling}（{miss.Reading}）{/if}</span>{#if miss.Gloss} <Gloss text={miss.Gloss} inline />{/if}</p>
          {/if}
          {#if miss.RetryHref}<button class="btn block" disabled={app.pending} onclick={() => app.start(miss.RetryHref)}>{app.t('mock.result.retry')}</button>{/if}
        </article>
      {/each}
    </div>
  {/if}

  <div class="dock inline">
    <button class="btn primary block" disabled={app.pending} onclick={() => app.go(`/ui/mock?set=${data.Set}`)}>{app.t('mock.result.again')}</button>
    <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('app.goHome')}</button>
  </div>
</section>
