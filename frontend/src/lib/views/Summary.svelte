<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import LearningDay from '../components/LearningDay.svelte';
  import { app } from '../controller.svelte';
  import { localizedReviewLabel } from '../i18n';
  import type { HomeData, SummaryData } from '../models';
  import { planInputs } from '../tracks';

  let { data }: { data: SummaryData } = $props();

  // A round from today's plan ends by pointing at the plan's next step rather than another round of the same.
  let today = $state.raw<HomeData | undefined>();
  $effect(() => {
    if (!app.fromPlan) return;
    let current = true;
    void app.planToday().then((home) => { if (current) today = home; });
    return () => { current = false; };
  });
  const plan = $derived(today ? planInputs(today, app.prefs.reviewKinds, app.prefs.focus) : undefined);
  let planOpen = $state(false);

  const percent = $derived(data.Total ? Math.round((data.Correct / data.Total) * 100) : 0);
  const message = $derived(
    percent === 100
      ? app.t('summary.msg100')
      : percent >= 80
        ? app.t('summary.msg80')
        : percent >= 50
          ? app.t('summary.msg50')
          : app.t('summary.msgLow'),
  );
</script>

<section class="summary">
  <h2>{app.t('summary.title')}</h2>
  <div class="score-ring" style:--p="{percent}">
    <div><strong>{data.Correct}</strong><span>/ {data.Total}</span></div>
  </div>
  <p class="center">{message}</p>
  <p class="hint">{app.t('summary.hint')}</p>

  {#if data.Missed.length}
    <h3 class="section-title">{app.t('summary.retryTitle')}</h3>
    <div class="list">
      {#each data.Missed as miss}
        <button class="row-btn" disabled={app.pending} onclick={() => app.start(miss.RetryHref)}>
          <span lang="ja">{localizedReviewLabel(miss.Label, app.locale)}</span><Icon name="next" />
        </button>
      {/each}
    </div>
  {/if}

  {#if today?.Day && plan}
    <div class="today">
      <LearningDay day={today.Day} track={plan.track} due={plan.due} beginner={plan.beginner} bind:open={planOpen} />
    </div>
  {/if}

  <div class="dock inline">
    <button class="btn block" class:primary={!planOpen} disabled={app.pending} onclick={() => app.start(data.AgainHref)}>{app.t('summary.again')}</button>
    <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('summary.home')}</button>
  </div>
</section>

<style>
  /* The plan card sets no top margin because it opens Home; here it follows the missed items. */
  .today { margin-top: var(--space-4); }
</style>
