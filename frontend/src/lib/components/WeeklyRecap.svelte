<script lang="ts">
  import { app } from '../controller.svelte';
  import { htmlLang, localizedReviewLabel } from '../i18n';
  import { milestoneLabel } from '../milestones';
  import type { WeeklyRecap } from '../models';

  let { recap }: { recap: WeeklyRecap } = $props();

  // A share of a handful of reviews says more about luck than about memory.
  const minReviews = 10;
  const week = $derived(recap.Week);
  const recallPct = $derived(week.Reviews ? Math.round((week.Recalled / week.Reviews) * 100) : 0);
</script>

<section class="card recap" aria-labelledby="recap-title">
  <h2 class="section-title" id="recap-title">{app.t('home.recap.title')}</h2>
  <p>{app.t('home.recap.days', { days: week.Days })}</p>
  {#if week.Met || week.Learned}<p>{app.t('home.recap.words', { met: week.Met, learned: week.Learned })}</p>{/if}
  {#if week.Reviews >= minReviews}<p>{app.t('home.recap.recall', { pct: recallPct, recalled: week.Recalled, reviews: week.Reviews })}</p>{/if}
  {#if recap.Milestones?.length}
    <ul>
      {#each recap.Milestones as milestone}<li>{milestoneLabel(milestone, app.locale)}</li>{/each}
    </ul>
  {/if}
  {#if recap.Comeback}
    <p>{app.t('home.recap.comeback')} <strong lang={app.targetLang}>{localizedReviewLabel(recap.Comeback, app.locale)}</strong></p>
  {/if}
  <button class="text-link" lang={htmlLang(app.locale)} onclick={() => app.closeRecap(week.Start)}>{app.t('home.recap.close')}</button>
</section>

<style>
  .recap p { margin: var(--space-1) 0; }
  .recap ul { margin: var(--space-1) 0; padding-inline-start: 1.2em; }
</style>
