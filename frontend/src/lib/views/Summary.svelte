<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import LearningDay from '../components/LearningDay.svelte';
  import { app } from '../controller.svelte';
  import { htmlLang, localizedReviewLabel } from '../i18n';
  import { milestoneLabel } from '../milestones';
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

  const previewLimit = 3;
  const gains = $derived(data.Gains && (data.Gains.Met || data.Gains.Learned) ? data.Gains : undefined);
  // The focus the learner studies on Home, or the first focus the round moved on.
  const trackGain = $derived(gains?.Tracks?.find((t) => t.ID === app.homeTrack) ?? (app.homeTrack ? undefined : gains?.Tracks?.[0]));
  const trackGainLabel = $derived.by(() => {
    const g = trackGain;
    if (!g) return '';
    const counts = { learned: g.Learned, total: g.Total, added: g.Added };
    if (g.Level) return app.t('summary.gains.level', { ...counts, level: g.Level });
    return g.Volume ? app.t('summary.gains.volumeLesson', { ...counts, volume: g.Volume, lesson: g.Lesson ?? 0 }) : app.t('summary.gains.lesson', { ...counts, lesson: g.Lesson ?? 0 });
  });
  // A short session reports each of its steps; a step it did not reach waits in today's plan.
  const steps = $derived(app.sessionSteps);
  const percent = $derived(data.Total ? Math.round((data.Correct / data.Total) * 100) : 0);
  const check = $derived(data.Check);
  /** Names the lesson a passed check leads to, as Home does. */
  const nextLabel = $derived.by(() => {
    const next = check?.Next;
    if (!check || !next) return '';
    if (next.Course === check.Course) return app.t('home.course.nextLesson', { lesson: next.Lesson });
    return next.Volume > 0 ? app.t('home.course.nextVolume', { volume: next.Volume }) : app.t('home.course.nextBook');
  });
  const message = $derived(
    check
      ? check.Passed
        ? app.t('summary.check.passed')
        : check.Finished
          ? app.t('summary.check.notYet', { need: Math.ceil((check.Total * 4) / 5), total: check.Total })
          : app.t('summary.check.unfinished')
      : data.Missed.length
      ? app.t('summary.msg50')
      : percent === 100
      ? app.t('summary.msg100')
      : percent >= 80
        ? app.t('summary.msg80')
        : app.t('summary.msgLow'),
  );
</script>

<section class="summary">
  <h2>{check ? app.t('summary.check.title', { lesson: check.Lesson }) : steps ? app.t('summary.session.title') : app.t('summary.title')}</h2>
  {#if data.Milestones?.length}
    <section class="card milestones-new" aria-labelledby="milestones-title">
      <h3 id="milestones-title"><Icon name="target" />{app.t('summary.milestones.title')}</h3>
      <ul>
        {#each data.Milestones as milestone}<li>{milestoneLabel(milestone, app.locale)}</li>{/each}
      </ul>
    </section>
  {/if}

  <div class="result">
    <div class="score-ring" style:--p="{percent}" role="img" aria-label={app.t('mock.result.score', { correct: data.Correct, total: data.Total, percent })}>
      <div><strong>{data.Correct}</strong><span>/ {data.Total}</span></div>
    </div>
    <div class="feedback">
      {#if data.Total || check}<p><strong>{message}</strong></p>{/if}
      {#if steps && data.Total}
        <p class="hint">{app.t('summary.session.firstAttempts', { correct: data.Correct, missed: data.Total - data.Correct })}</p>
      {:else}
        <p class="hint">{app.t('summary.hint')}</p>
      {/if}
    </div>
  </div>

  {#if steps}
    <ol class="session-steps">
      {#each steps as step}
        <li>
          <span>{step.name}</span>
          <span class="muted">{step.skipped ? app.t('summary.session.skipped') : step.total ? app.t('summary.session.score', { correct: step.correct, total: step.total }) : app.t('summary.session.notReached')}</span>
        </li>
      {/each}
    </ol>
  {/if}

  {#if gains}
    <section class="card gains" aria-labelledby="gains-title">
      <h3 class="section-title" id="gains-title">{app.t('summary.gains.title')}</h3>
      {#if trackGain}
        <p>{trackGainLabel}</p>
        <div class="bar" role="progressbar" aria-label={trackGainLabel} aria-valuemin="0" aria-valuemax={trackGain.Total} aria-valuenow={trackGain.Learned}>
          <span style:width="{trackGain.Total ? Math.round((trackGain.Learned / trackGain.Total) * 100) : 0}%"></span>
        </div>
      {/if}
      {#if gains.Learned}
        <p>{app.t('summary.gains.learned', { count: gains.Learned })}</p>
        <p class="gain-words" lang={app.targetLang}>{(gains.Words ?? []).map((w) => localizedReviewLabel(w, app.locale)).join(app.t('common.listSep'))}{#if gains.Learned > (gains.Words?.length ?? 0)} <small class="muted" lang={htmlLang(app.locale)}>{app.t('summary.gains.more', { count: gains.Learned - (gains.Words?.length ?? 0) })}</small>{/if}</p>
      {/if}
      {#if gains.Met}<p class="hint">{app.t('summary.gains.met', { count: gains.Met })}</p>{/if}
    </section>
  {/if}

  {#if today?.Day && plan}
    <div class="today">
      <LearningDay day={today.Day} track={plan.track} due={plan.due} beginner={plan.beginner} quiet={!!check?.Next} bind:open={planOpen} />
    </div>
  {/if}

  <div class="dock inline">
    {#if check?.Next}
      {@const next = check.Next}
      <button class="btn block primary" disabled={app.pending} onclick={() => app.advanceLesson(next.Course, next.Lesson)}>{nextLabel}</button>
    {/if}
    {#if !steps}<button class="btn block" class:primary={!planOpen && !check?.Next} disabled={app.pending} onclick={() => app.start(data.AgainHref)}>{app.t(check ? 'summary.check.again' : 'summary.again')}</button>{/if}
    {#if steps && data.Missed.length && today?.RolePlayAvailable}
      <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/role-play?scene=weak_words')}>{app.t('summary.session.speak')}</button>
    {/if}
    <button class="btn block" class:ghost={!steps} class:primary={steps && !planOpen} disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('summary.home')}</button>
  </div>

  {#if data.Missed.length}
    {#snippet missedItems(items: SummaryData['Missed'])}
      <div class="list">
        {#each items as miss}
          <button class="row-btn" disabled={app.pending} onclick={() => app.start(miss.RetryHref)}>
            <span lang={app.targetLang}>{localizedReviewLabel(miss.Label, app.locale)}</span><Icon name="next" />
          </button>
        {/each}
      </div>
    {/snippet}
    <h3 class="section-title">{app.t('summary.retryTitle')} ({data.Missed.length})</h3>
    {@render missedItems(data.Missed.slice(0, previewLimit))}
    {#if data.Missed.length > previewLimit}
      <details>
        <summary>{app.t('mock.result.missed')} (+{data.Missed.length - previewLimit})</summary>
        {@render missedItems(data.Missed.slice(previewLimit))}
      </details>
    {/if}
  {/if}
</section>

<style>
  .result { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-4); }
  .score-ring { width: 6rem; margin: 0 auto; }
  .score-ring strong { font-size: var(--text-jumbo); }
  .feedback { flex: 1 1 11rem; }
  .today { margin-top: var(--space-4); }
  .gains { margin-top: var(--space-4); }
  .milestones-new { margin-bottom: var(--space-4); border-color: var(--accent); }
  .milestones-new h3 { display: flex; align-items: center; gap: var(--space-2); margin: 0 0 var(--space-2); color: var(--accent); }
  .milestones-new ul { margin: 0; padding-inline-start: 1.2em; }
  .gains p { margin: var(--space-1) 0; }
  .gain-words { overflow-wrap: anywhere; }
  .session-steps { display: grid; gap: var(--space-1); margin: var(--space-4) 0 0; padding: 0; list-style: none; }
  .session-steps li { display: flex; justify-content: space-between; gap: var(--space-2); overflow-wrap: anywhere; }
  .row-btn span { overflow-wrap: anywhere; }
</style>
