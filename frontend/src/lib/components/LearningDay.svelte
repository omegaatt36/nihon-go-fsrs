<script lang="ts">
  import { reviewRounds, timedReviews } from '../review-round';
  import { app } from '../controller.svelte';
  import { courseGrammarHref, courseHref, courseLessonWordHref, courseOrderHref, courseSentenceHref, defaultSettings, quizHref, reviewHref, wordPathHref } from '../settings';
  import type { CatchUp, CourseTrack, HomeData, LessonStep, Track } from '../models';
  import type { MessageKey } from '../i18n';
  import { REVIEW_BACKLOG, defaultSecondsPerAnswer, planSession, planTimedSession, sessionMinutes, type StepCandidate } from '../guided-session';

  // quiet leaves the main button to another action on the screen, such as an unfinished round;
  // open tells the screen whether a step is left, so it can take the main button back once none is.
  let { day, track, due, beginner, quiet = false, open = $bindable(false) }: { day: NonNullable<HomeData['Day']>; track: Track | undefined | null; due: number; beginner: boolean; quiet?: boolean; open?: boolean } = $props();

  const goal = 5;
  let byCount = $state(false);
  const pace = $derived(day.SecondsPerDrill ?? 0);
  const timed = $derived(timedReviews(due, pace));
  function practiceHref() {
    return due ? reviewHref(app.prefs.reviewKinds) : drillHref();
  }
  function drillHref() {
    if (beginner) return quizHref(defaultSettings, 'kana');
    if (track?.Course?.LessonTotal) return courseHref(app.settings, track.Course.ID, track.Course.CurrentLesson, true);
    if (track?.Words && track.Words.Learned < track.Words.Total) return wordPathHref(app.settings, track.Words.Set);
    return quizHref(app.settings, 'kana');
  }

  const practiceLeft = $derived(due ? Math.min(goal - day.Drills, due) : goal - day.Drills);
  function practice() {
    if (practiceLeft > 0) return app.start(practiceHref(), 'push', practiceLeft);
  }

  function shadowDetail() {
    const lines = day.Title || app.t('home.day.lines');
    return day.ShadowDue ? `${lines} · ${app.t('home.day.shadowDue', { count: day.ShadowDue })}` : lines;
  }

  // drill marks a step a short session can take: a round of questions rather than a page of its own.
  type Step = { name: string; detail: string; count: number; goal: number; more?: boolean; countText?: string; run: () => unknown; drill?: Omit<StepCandidate, 'name'> };

  // A textbook focus turns the day into the current lesson's path.
  const course = $derived(track?.Course?.Today?.length ? track.Course : undefined);

  function lessonStep(c: CourseTrack, step: LessonStep): Step {
    const left = Math.max(step.Goal - step.Count, 1);
    const back = step.CatchUp;
    const hrefs: Record<Exclude<LessonStep['Kind'], 'rolePlay'>, string> = {
      words: back ? courseHref(app.settings, back.Course, back.Lesson) : courseHref(app.settings, c.ID, c.CurrentLesson, true),
      lessonWords: courseLessonWordHref(c.ID, c.CurrentLesson, true),
      grammar: courseGrammarHref(c.ID, c.CurrentLesson, true),
      sentences: courseSentenceHref(app.settings, c.ID, c.CurrentLesson, true),
      order: courseOrderHref(c.ID, c.CurrentLesson, true),
    };
    const href = step.Kind === 'rolePlay' ? '' : hrefs[step.Kind];
    const detail = back
      ? catchUpDetail(c, back)
      : step.Kind === 'words'
        ? app.t('home.day.lesson.wordsDetail', { learned: c.LessonLearned, total: c.LessonTotal })
        : app.t(`home.day.lesson.${step.Kind}Detail` as MessageKey);
    return {
      name: app.t(`home.day.lesson.${step.Kind}` as MessageKey), detail, count: step.Count, goal: step.Goal,
      run: href ? () => app.start(href, 'push', left) : () => app.go(`/ui/role-play?course=${c.ID}`).then(() => {}),
      drill: href ? { href, left } : undefined,
    };
  }

  // Another volume's lesson names its volume; this volume's needs only its number.
  function catchUpDetail(c: CourseTrack, back: CatchUp): string {
    return back.Course !== c.ID && back.Volume > 0
      ? app.t('home.day.lesson.catchUpVolumeDetail', { volume: back.Volume, lesson: back.Lesson, count: back.Unmet })
      : app.t('home.day.lesson.catchUpDetail', { lesson: back.Lesson, count: back.Unmet });
  }

  // Review opens a lesson day, so old cards are kept before new ones come in;
  // cards that come due during the day reopen it.
  function reviewStep(): Step {
    const detail = !due ? 'home.day.reviewClear' : due >= REVIEW_BACKLOG ? 'home.day.reviewBacklog' : 'home.day.reviewLeft';
    return {
      name: app.t('home.day.review'), detail: app.t(detail, { count: due }),
      count: due ? 0 : 1, goal: 1, countText: due ? String(due) : '✓',
      run: () => app.start(reviewHref(app.prefs.reviewKinds)),
      drill: { href: reviewHref(app.prefs.reviewKinds), left: due, review: true },
    };
  }

  const recording = typeof MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia;
  const steps = $derived.by(() => {
    const list: Step[] = course
      ? [reviewStep(), ...(course.Today ?? []).map((step) => lessonStep(course, step))]
      : [{
        name: app.t(due && day.Drills < goal ? 'home.day.review' : 'home.day.practice'),
        detail: due ? app.t('home.day.reviewLeft', { count: due }) : beginner ? app.t('home.kanaStart.button') : app.t('home.day.answers'),
        count: day.Drills, goal, run: practice,
        drill: { href: practiceHref(), left: practiceLeft, review: due > 0 },
      }];
    // Past the day's goal, due sentences still wait in the reading list, so the
    // finished step stays open while any are due.
    if (recording && (day.Article || day.Shadowed >= 3)) list.push({
      name: app.t('home.day.shadow'), detail: shadowDetail(),
      count: day.Shadowed, goal: 3, more: day.ShadowDue > 0,
      run: () => app.go(`/ui/reading?source=${day.ShadowSource || 'n5'}${day.Shadowed >= 3 ? '' : '&shadow=daily'}`).then(() => {}),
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
  $effect(() => { open = !!next; });
  // The open drill steps, from the next one on, become one short session; pages such as shadowing stay steps of their own.
  let minutes = $state<typeof sessionMinutes[number]>();
  const session = $derived.by(() => {
    if (!next?.drill) return [];
    const candidates = steps.flatMap(s => s.count < s.goal && s.drill ? [{ name: s.name, ...s.drill }] : []);
    if (!minutes) return planSession(candidates);
    const practice = course ? undefined : { name: app.t('home.day.practice'), href: drillHref() };
    return planTimedSession(candidates, minutes, pace, practice);
  });
  const sessionQuestions = $derived(session.reduce((sum, step) => sum + step.count, 0));
</script>

<section class="card day" aria-labelledby="learning-day">
  <div class="heading">
    <h2 id="learning-day">{course ? app.t('home.day.lessonTitle', { lesson: course.CurrentLesson }) : app.t('home.day.title')}</h2>
    <small>{app.t('home.day.count', { done, total: steps.length })}</small>
  </div>
  {#each steps as step, index}
    <button class="step" aria-current={step === next ? "step" : undefined} disabled={app.pending || (step.count >= step.goal && !step.more)} onclick={step.run}>
      <span class="marker" class:complete={step.count >= step.goal} aria-hidden="true">{step.count >= step.goal ? '✓' : index + 1}</span>
      <span class="label"><strong>{step.name}</strong><small>{step.detail}</small></span>
      <span class="count">{step.countText ?? `${Math.min(step.count, step.goal)} / ${step.goal}`}</span>
      {#if step.goal > 1}
        <span class="bar thin" aria-hidden="true"><span style:width={Math.min(step.count / step.goal, 1) * 100 + '%'}></span></span>
      {/if}
    </button>
  {/each}
  {#if session.length}
    {#if !quiet && app.screen.view === 'home'}
      <div class="duration" role="group" aria-label={app.t('home.day.duration')}>
        <small>{app.t('home.day.duration')}</small>
        {#each sessionMinutes as size}
          <button disabled={app.pending} aria-pressed={minutes === size} onclick={() => minutes = minutes === size ? undefined : size}>
            {app.t('home.day.minutes', { minutes: size })}
          </button>
        {/each}
      </div>
      {#if minutes}
        <small class="session-steps" role="status">{app.t('home.day.estimate', { minutes: Math.ceil(sessionQuestions * (pace || defaultSecondsPerAnswer) / 60) })} · {pace ? app.t('home.day.pace') : app.t('home.day.defaultPace', { seconds: defaultSecondsPerAnswer })}</small>
      {/if}
    {/if}
    <button class="btn block" class:primary={!quiet} disabled={app.pending} onclick={() => app.startSession(session)}>{app.t('home.day.session', { count: sessionQuestions })}</button>
    {#if session.length > 1}<small class="session-steps">{session.map((step) => step.name).join(' → ')}</small>{/if}
  {:else if next}
    <button class="btn block" class:primary={!quiet} disabled={app.pending} onclick={next.run}>{app.t(next.count ? 'home.day.start' : 'home.day.begin', { name: next.name })}</button>
  {:else}
    <strong role="status">✓ {app.t('home.day.complete')}</strong>
  {/if}
  {#if !course && day.Drills >= goal && due > 0}
    <div class="extra" role="group" aria-label={app.t('home.day.review')}>
      {#if timed.length}
        <div class="heading">
          <small>{app.t(byCount ? 'home.day.byCount' : 'home.day.pace')}</small>
          <button class="text-link" onclick={() => byCount = !byCount}>{app.t(byCount ? 'home.day.byTime' : 'home.day.byCount')}</button>
        </div>
      {/if}
      {#if timed.length && !byCount}
        {#each timed as size}
          <button class="btn" disabled={app.pending} onclick={() => app.start(reviewHref(app.prefs.reviewKinds), 'push', size)}>{app.t('home.day.timedReview', { count: size, minutes: Math.ceil(size * pace / 60) })}</button>
        {/each}
      {:else}
        {#each reviewRounds(due) as size}
          <button class="btn" disabled={app.pending} onclick={() => app.start(reviewHref(app.prefs.reviewKinds), 'push', size)}>{app.t('home.day.reviewBatch', { count: size })}</button>
        {/each}
      {/if}
    </div>
  {/if}
</section>

<style>
  .day { display: grid; gap: var(--space-2); margin: 0 0 var(--space-4); container-type: inline-size; }
  .extra { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .extra .heading { flex-basis: 100%; flex-wrap: wrap; }
  .extra .btn { flex: 1 1 auto; width: auto; max-width: 100%; white-space: normal; }
  .day .btn { margin: var(--space-1) 0 0; }
  .duration { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-1); }
  .duration small { margin-right: auto; }
  .duration button { flex: 1 0 auto; min-width: 44px; min-height: 44px; padding: var(--space-1); border: 1px solid transparent; border-radius: var(--radius-control); background: var(--surface-2); color: inherit; font: inherit; font-size: var(--text-label); cursor: pointer; }
  .duration button[aria-pressed="true"] { background: var(--accent-soft); border-color: var(--accent); font-weight: 700; }
  .session-steps { text-align: center; overflow-wrap: anywhere; }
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
  /* With enlarged text the count column would squeeze step names to a few letters a line. */
  @container (max-width: 15rem) {
    .step { grid-template-columns: auto minmax(0, 1fr); }
    .count { grid-column: 2; }
  }
</style>
