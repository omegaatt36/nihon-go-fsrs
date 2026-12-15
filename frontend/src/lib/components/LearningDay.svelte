<script lang="ts">
  import { app } from '../controller.svelte';
  import type { HomeData, Track } from '../models';
  import type { MessageKey } from '../i18n';

  let { day, track, due, beginner }: { day: NonNullable<HomeData['Day']>; track: Track | undefined | null; due: number; beginner: boolean } = $props();

  function practice() {
    if (due) return app.startReview();
    if (beginner) return app.startHiragana();
    if (track?.Course?.LessonTotal) return app.startCourse(track.Course.ID, track.Course.CurrentLesson, true);
    if (track?.Words && track.Words.Learned < track.Words.Total) return app.startWordPath(track.Words.Set);
    return app.startDrill('kana');
  }

  const recording = typeof MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia;
  const steps = $derived.by(() => {
    const list = [{
      name: app.t(due ? 'home.day.review' : 'home.day.practice'),
      detail: app.t('home.day.answers'),
      count: day.Drills, goal: 5, run: practice,
    }];
    if (recording && (day.Article || day.Shadowed >= 3)) list.push({
      name: app.t('home.day.shadow'), detail: day.Title || app.t('home.day.lines'),
      count: day.Shadowed, goal: 3, run: () => app.go('/ui/reading?source=n5&shadow=daily').then(() => {}),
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
  {#each steps as step}
    <button class="step" disabled={app.pending || step.count >= step.goal} onclick={step.run}>
      <span class="badge" class:complete={step.count >= step.goal} aria-hidden="true">{step.count >= step.goal ? '✓' : '○'}</span>
      <span class="label"><strong>{step.name}</strong><small>{step.detail}</small></span>
      <span>{Math.min(step.count, step.goal)} / {step.goal}</span>
      <progress aria-label={step.name} value={Math.min(step.count, step.goal)} max={step.goal}></progress>
    </button>
  {/each}
  {#if next}
    <button class="btn primary block" disabled={app.pending} onclick={next.run}>{app.t('home.day.start', { name: next.name })}</button>
  {:else}
    <strong role="status">✓ {app.t('home.day.complete')}</strong>
  {/if}
</section>

<style>
  .day { display: grid; gap: .8rem; margin-bottom: 1rem; }
  .heading { display: flex; align-items: baseline; justify-content: space-between; gap: .5rem; }
  h2 { margin: 0; font-size: 1.12rem; }
  small { color: var(--ink-2); }
  .step { display: grid; grid-template-columns: auto 1fr auto; align-items: center; gap: .35rem .75rem; text-align: left; font: inherit; color: inherit; background: none; border: 0; padding: .2rem; cursor: pointer; }
  .step:disabled { cursor: default; opacity: 1; }
  .label { display: grid; gap: .15rem; }
  .badge { color: var(--ink-2); font-size: 1.2rem; }
  .complete { color: var(--accent); }
  progress { grid-column: 2 / -1; width: 100%; height: .4rem; accent-color: var(--accent); }
</style>
