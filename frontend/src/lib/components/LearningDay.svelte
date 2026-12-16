<script lang="ts">
  import { app } from '../controller.svelte';
  import { courseHref, defaultSettings, quizHref, reviewHref, wordPathHref } from '../settings';
  import type { HomeData, Track } from '../models';
  import type { MessageKey } from '../i18n';

  let { day, track, due, beginner }: { day: NonNullable<HomeData['Day']>; track: Track | undefined | null; due: number; beginner: boolean } = $props();

  const goal = 5;
  function practiceHref() {
    if (due) return reviewHref(app.prefs.reviewKinds);
    if (beginner) return quizHref(defaultSettings, 'kana');
    if (track?.Course?.LessonTotal) return courseHref(app.settings, track.Course.ID, track.Course.CurrentLesson, true);
    if (track?.Words && track.Words.Learned < track.Words.Total) return wordPathHref(app.settings, track.Words.Set);
    return quizHref(app.settings, 'kana');
  }

  function practice() {
    const remaining = goal - day.Drills;
    if (remaining > 0) return app.start(practiceHref(), 'push', due ? Math.min(remaining, due) : remaining);
  }

  function shadowDetail() {
    const lines = day.Title || app.t('home.day.lines');
    return day.ShadowDue ? `${lines} · ${app.t('home.day.shadowDue', { count: day.ShadowDue })}` : lines;
  }

  type Step = { name: string; detail: string; count: number; goal: number; more?: boolean; run: () => unknown };

  const recording = typeof MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia;
  const steps = $derived.by(() => {
    const list: Step[] = [{
      name: app.t(due && day.Drills < goal ? 'home.day.review' : 'home.day.practice'),
      detail: beginner ? app.t('home.kanaStart.button') : app.t('home.day.answers'),
      count: day.Drills, goal, run: practice,
    }];
    // Past the day's goal, due sentences still wait in the reading list, so the
    // finished step stays open while any are due.
    if (recording && (day.Article || day.Shadowed >= 3)) list.push({
      name: app.t('home.day.shadow'), detail: shadowDetail(),
      count: day.Shadowed, goal: 3, more: day.ShadowDue > 0,
      run: () => app.go(day.Shadowed >= 3 ? '/ui/reading?source=n5' : '/ui/reading?source=n5&shadow=daily').then(() => {}),
    });
    if (day.Mission) list.push({
      name: app.t('home.day.mission'),
      detail: day.Spoke ? app.t('home.day.exchange') : app.t(`rolePlay.scenario.${day.Mission}.title` as MessageKey),
      count: Number(day.Spoke), goal: 1, run: () => app.go('/ui/live?mission=' + day.Mission).then(() => {}),
    });
    return list;
  });
  const done = $derived(steps.filter(s => s.count >= s.goal).length);
  const next = $derived(steps.find(s => s.count < s.goal));
</script>

<section class="card day" aria-labelledby="learning-day">
  <div class="heading">
    <h2 id="learning-day">{app.t('home.day.title')}</h2>
    <small>{app.t('home.day.count', { done, total: steps.length })}</small>
  </div>
  {#each steps as step, index}
    <button class="step" aria-current={step === next ? "step" : undefined} disabled={app.pending || (step.count >= step.goal && !step.more)} onclick={step.run}>
      <span class="marker" class:complete={step.count >= step.goal} aria-hidden="true">{step.count >= step.goal ? '✓' : index + 1}</span>
      <span class="label"><strong>{step.name}</strong><small>{step.detail}</small></span>
      <span class="count">{Math.min(step.count, step.goal)} / {step.goal}</span>
      {#if step.goal > 1}
        <span class="bar thin" aria-hidden="true"><span style:width={Math.min(step.count / step.goal, 1) * 100 + '%'}></span></span>
      {/if}
    </button>
  {/each}
  {#if next}
    <button class="btn primary block" disabled={app.pending} onclick={next.run}>{app.t(next.count ? 'home.day.start' : 'home.day.begin', { name: next.name })}</button>
  {:else}
    <strong role="status">✓ {app.t('home.day.complete')}</strong>
  {/if}
</section>

<style>
  .day { display: grid; gap: var(--space-2); margin: 0 0 var(--space-4); }
  .day .btn { margin: var(--space-1) 0 0; }
  .heading { display: flex; align-items: baseline; justify-content: space-between; gap: var(--space-2); }
  h2 { margin: 0; font-size: var(--text-heading); }
  small { color: var(--ink-2); }
  .step { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; min-height: 3rem; align-items: center; gap: var(--space-1) var(--space-2); text-align: left; font: inherit; color: inherit; background: none; border: 0; padding: var(--space-2) var(--space-2); border-radius: var(--radius-control); cursor: pointer; }
  .step:disabled { cursor: default; opacity: 1; }
  .label { display: grid; overflow-wrap: anywhere; gap: var(--space-1); }
  .marker { display: grid; place-items: center; width: 1.6rem; height: 1.6rem; border-radius: 50%; background: var(--surface-2); color: var(--ink-2); font-size: var(--text-caption); font-weight: 700; }
  .step[aria-current] { background: var(--accent-soft); }
  .step[aria-current] .marker { background: var(--accent); color: var(--accent-ink); }
  .step[aria-current] .bar { background: var(--surface); }
  .complete { background: var(--good-soft); color: var(--good); }
  .count { font-size: var(--text-label); font-variant-numeric: tabular-nums; }
  .bar { grid-column: 2 / -1; }
</style>
