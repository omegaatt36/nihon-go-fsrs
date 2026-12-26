<script lang="ts">
  import { wordSpeech } from '../audio';
  import { app } from '../controller.svelte';
  import AudioButton from '../components/AudioButton.svelte';
  import LessonDialogue from '../components/LessonDialogue.svelte';
  import Shadowing from '../components/Shadowing.svelte';
  import type { CourseData, CourseLesson } from '../models';

  let { data }: { data: CourseData } = $props();
  let shadowKey = $state('');
  $effect(() => {
    void data.ID;
    shadowKey = '';
  });

  // A first textbook becomes the home focus by default. Importing one is not a
  // choice to switch, so the focus the home screen showed stays until the
  // learner picks "use for my plan".
  $effect(() => {
    if (data.Imported && !app.prefs.focus && app.homeTrack) app.setPrefs({ focus: app.homeTrack });
  });

  const summaries: Record<number, HTMLElement | undefined> = $state({});
  $effect(() => {
    const opened = summaries[data.OpenLesson];
    opened?.focus({ preventScroll: true });
    opened?.scrollIntoView({ block: 'start' });
  });

  function useCourse(): void {
    app.setPrefs({ focus: `course:${data.ID}` });
    void app.go('/ui/home');
  }

  const lessons = $derived(data.Lessons ?? []);
  const current = $derived(lessons.find((l) => l.Number === data.CurrentLesson));
  const reached = $derived(lessons.filter((l) => l.Number <= data.CurrentLesson));
  const reachedMatched = $derived(reached.reduce((sum, l) => sum + l.Matched, 0));
  const reachedLearned = $derived(reached.reduce((sum, l) => sum + l.Learned, 0));
  const lessonName = (number: number, title: string) => title || app.t('course.lessonTitle', { number });
  // The check is what unlocks the next lesson, so while the current lesson can
  // be checked and is not yet passed it sits right under the main drill button.
  // Drilling stays the main action: the check opens before any word is learned.
  const checkDue = $derived(!!current?.Check?.Ready && !current.Check.Passed && !current.CanDo.Done);
  const checkLabel = (check: NonNullable<CourseLesson['Check']>) =>
    check.Total ? app.t('course.lessonCheckBest', { correct: check.Correct, total: check.Total }) : app.t('course.lessonCheck');
  // The sentence drill needs a translation on each sentence and four distinct ones to choose from.
  const sentenceCount = (list: CourseLesson[]) => new Set(list.flatMap((l) => (l.Examples ?? []).filter((e) => e.JA && e.ZH).map((e) => e.JA))).size;
  const reachedSentences = $derived(sentenceCount(reached));
  const reachedGrammar = $derived(reached.reduce((sum, l) => sum + (l.Grammar?.length ?? 0), 0));
  const reachedOrders = $derived(reached.reduce((sum, l) => sum + (l.Orders ?? 0), 0));
  // The AI partner replays the current lesson's dialogue, keeping to the words reached so far.
  const dialogueRolePlay = (lesson: CourseLesson) =>
    data.RolePlay && lesson.Number === data.CurrentLesson && (lesson.Dialogue?.length ?? 0) >= 2
      ? () => void app.go(`/ui/role-play?course=${data.ID}&scene=lesson_dialogue`)
      : undefined;
</script>

<h2>{data.Title}</h2>

{#if data.Imported}
  {@const imported = data.Imported}
  <section class="notice good">
    <p>{#if imported.Partial}{app.t('course.importedUpdatedPrefix', { lessons: (imported.Lessons ?? []).map((n) => app.t('course.lessonTitle', { number: n })).join(app.t('common.listSep')) })}{/if}{app.t('course.importedSummary', { entries: imported.Entries, drilled: imported.Matched + imported.Own })}</p>
    {#if imported.Unmatched?.length}
      <p>{app.t('course.importedUnmatched')} <span lang={app.targetLang}>{imported.Unmatched.join(app.t('common.listSep'))}</span>{#if imported.Own > imported.Unmatched.length}…{/if}</p>
    {/if}
    {#if imported.Skipped > 0}<p>{app.t(app.courseWordKind === 'lesson_word' ? 'course.importedSkippedNoMeaning' : 'course.importedSkipped', { count: imported.Skipped })}</p>{/if}
    <button class="btn block use-course" disabled={app.pending} onclick={useCourse}>{app.t('course.useForPlan')}</button>
    <button class="btn ghost block keep-track" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('course.keepPlan')}</button>
  </section>
{/if}

<section class="card">
  <form class="current" onsubmit={(event) => app.submitForm(event, '/ui/course/current')}>
    <input type="hidden" name="id" value={data.ID} />
    <label class="field">{app.t('course.currentLabel')}
      <select name="lesson" value={data.CurrentLesson}>
        {#each lessons as lesson}<option value={lesson.Number}>{lessonName(lesson.Number, lesson.Title)}</option>{/each}
      </select>
    </label>
    <button class="btn block" disabled={app.pending}>{app.t('course.saveLesson')}</button>
  </form>
  <p class="hint">{app.t('course.reachedSummary', { lesson: current ? lessonName(current.Number, current.Title) : app.t('course.lessonTitle', { number: data.CurrentLesson }), matched: reachedMatched, learned: reachedLearned })}</p>
  <button class="btn primary block" disabled={app.pending || reachedMatched < 4} onclick={() => app.startCourse(data.ID, data.CurrentLesson)}>{app.t('course.drillCurrentWords')}</button>
  {#if checkDue && current?.Check}
    <button class="btn block lesson-check" disabled={app.pending} onclick={() => app.startLessonCheck(data.ID, data.CurrentLesson)}>{checkLabel(current.Check)}</button>
  {/if}
  {#if reachedMatched < 4}<p class="hint">{app.t('course.minWordsHint')}</p>{/if}
  {#if reachedSentences >= 4}
    <button class="btn block" disabled={app.pending} onclick={() => app.startCourseSentences(data.ID, data.CurrentLesson)}>{app.t('course.drillSentences', { count: reachedSentences })}</button>
  {/if}
  {#if reachedGrammar > 0}
    <button class="btn block" disabled={app.pending} onclick={() => app.startCourseGrammar(data.ID, data.CurrentLesson)}>{app.t('course.drillGrammar', { count: reachedGrammar })}</button>
  {/if}
  {#if reachedOrders > 0}
    <button class="btn block" disabled={app.pending} onclick={() => app.startCourseOrder(data.ID, data.CurrentLesson)}>{app.t('course.drillOrder', { count: reachedOrders })}</button>
  {/if}
</section>

{#each lessons as lesson}
  <details class="card lesson" open={lesson.Number === (data.OpenLesson || data.CurrentLesson)}>
    <summary bind:this={summaries[lesson.Number]}>
      <strong>{lessonName(lesson.Number, lesson.Title)}</strong>
      <small class="muted">{app.t('course.lessonMastered', { learned: lesson.Learned, matched: lesson.Matched })}{#if lesson.CanDo.Sentences}{app.t('course.lessonUnderstood', { understood: lesson.CanDo.Understood, sentences: lesson.CanDo.Sentences })}{/if}{#if lesson.Words > lesson.Matched}{app.t('course.lessonUnmatchedCount', { count: lesson.Words - lesson.Matched })}{/if}</small>
      {#if lesson.CanDo.Done}<span class="chip good">✓ {app.t('course.lessonDone')}</span>{:else if lesson.Check?.Passed}<span class="chip good">✓ {app.t('course.lessonCheckPassed')}</span>{/if}
    </summary>
    {#if lesson.Check?.Ready && !(lesson.Number === data.CurrentLesson && checkDue)}
      <button class="btn block lesson-check" disabled={app.pending} onclick={() => app.startLessonCheck(data.ID, lesson.Number)}>{checkLabel(lesson.Check)}</button>
    {/if}
    <table class="entry-table">
      <tbody>
        {#each lesson.Entries ?? [] as entry}
          <tr class:unmatched={!entry.Key}>
            <td class="entry-word" lang={app.targetLang}>{entry.Word || entry.Reading}{#if entry.Learned} ✓{/if}</td>
            <td class="entry-reading muted" lang={app.targetLang}>{entry.Word && entry.Reading !== entry.Word ? entry.Reading : ''}</td>
            <td class="entry-meaning">{entry.Meaning}{#if entry.POS}<small class="muted entry-tag">{entry.POS}</small>{/if}{#if !entry.Key}<small class="muted entry-tag">{app.t('course.notDrilled')}</small>{:else if entry.Own}<small class="muted entry-tag">{app.t('course.ownWord')}</small>{/if}</td>
            <td class="entry-audio">
              <div class="entry-audio-stack">
                <AudioButton audio={entry.Audio ?? ''} text={wordSpeech(entry, app.config?.Language?.Reading)} />
                {#if entry.PitchDemoAudio}
                  <div class="entry-pitch-demo">
                    {#if entry.PitchDemoText}<span class="chip" lang={app.targetLang}>{entry.PitchDemoText}</span>{:else}<span class="chip">{app.t('word.pitchDemo')}</span>{/if}
                    <AudioButton audio={entry.PitchDemoAudio} text={entry.PitchDemoText ?? ''} />
                  </div>
                {/if}
              </div>
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#if lesson.Grammar?.length}
      <section class="grammar">
        <h3>{app.t('course.grammarHeading')}</h3>
        {#each lesson.Grammar as point}
          <div class="grammar-point">
            <p><strong>{point.Title}</strong></p>
            <p class="pattern" lang={app.targetLang}>{point.Pattern}</p>
            <p>{point.Note}</p>
            {#if point.Examples?.length}
              {@const example = point.Examples[0]}
              <div class="grammar-example">
                <p class="muted"><span lang={app.targetLang}>{example.JA}</span> <small>{example.ZH}</small></p>
                <AudioButton audio={example.Audio ?? ''} text={example.JA} />
              </div>
            {/if}
          </div>
        {/each}
        <button class="btn block" disabled={app.pending} onclick={() => app.startCourseGrammar(data.ID, lesson.Number, true)}>{app.t('course.lessonGrammarOnly')}</button>
      </section>
    {/if}
    {#if lesson.Dialogue?.length}
      {#key lesson.Number}
        <LessonDialogue lines={lesson.Dialogue} rolePlay={dialogueRolePlay(lesson)} />
      {/key}
    {/if}
    {#if lesson.Examples?.length}
      <ul class="examples">
        {#each lesson.Examples as example, idx}
          {@const key = `${lesson.Number}:${idx}`}
          {@const shadowing = shadowKey === key}
          <li>
            <div class="example-item">
              <div class="example-text">
                <span lang={app.targetLang}>{example.JA}</span>{#if example.Understood} <span title={app.t('course.exampleUnderstood')} aria-label={app.t('course.exampleUnderstood')}>✓</span>{/if}{#if example.ZH}<br /><small class="muted">{example.ZH}</small>{/if}
              </div>
              <div class="example-actions">
                <AudioButton audio={example.Audio ?? ''} text={example.JA} />
                <button type="button" class="btn ghost small" aria-expanded={shadowing} onclick={() => { shadowKey = shadowing ? '' : key; }}>{app.t(shadowing ? 'course.shadowClose' : 'course.shadowExample')}</button>
              </div>
            </div>
            {#if shadowing}
              {#key key}
                <Shadowing text={example.JA} audio={example.Audio ?? ''} />
              {/key}
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    <button class="btn block" disabled={app.pending || lesson.Matched < 4} onclick={() => app.startCourse(data.ID, lesson.Number, true)}>{app.t('course.lessonWordsOnly')}</button>
    {#if sentenceCount([lesson]) >= 4}
      <button class="btn block" disabled={app.pending} onclick={() => app.startCourseSentences(data.ID, lesson.Number, true)}>{app.t('course.lessonSentencesOnly')}</button>
    {/if}
    {#if lesson.Orders}
      <button class="btn block" disabled={app.pending} onclick={() => app.startCourseOrder(data.ID, lesson.Number, true)}>{app.t('course.lessonOrderOnly')}</button>
    {/if}
  </details>
{/each}

<button class="btn block danger" disabled={app.pending} onclick={() => app.deleteCourse(data.ID, data.Title)}>{app.t('course.delete')}</button>

<style>
  .lesson > summary { scroll-margin-top: calc(var(--inset-top) + var(--space-3)); }
  .entry-audio { text-align: right; vertical-align: top; }
  /* Part of speech and drill notes read as tags beside the meaning, not as more of it. */
  .entry-tag { margin-inline-start: .5em; padding: 0 .35em; border: 1px solid var(--line); border-radius: .3em; white-space: nowrap; }
  .entry-audio-stack { display: inline-flex; flex-direction: column; align-items: flex-end; gap: .3rem; }
  .entry-pitch-demo { display: inline-flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: .35rem; }
  .grammar-example { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: .4rem; margin-top: .2rem; }
  .grammar-example p { min-width: 0; flex: 1 1 11rem; margin: 0; }
  .example-item { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: .4rem; }
  .example-text { min-width: 0; flex: 1 1 11rem; }
  .example-actions { display: inline-flex; flex-wrap: wrap; align-items: center; gap: .35rem; }

  @media (max-width: 420px) {
    .entry-table, .entry-table tbody { display: block; width: 100%; }
    .entry-table tr {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      gap: .15rem .5rem;
      padding: .45rem 0;
      border-bottom: 1px solid var(--line);
    }
    .entry-table td { border-bottom: 0; padding: 0; min-width: 0; overflow-wrap: anywhere; }
    .entry-word { grid-column: 1; font-weight: 600; }
    .entry-reading { grid-column: 1; font-size: .82rem; }
    .entry-reading:empty { display: none; }
    .entry-meaning { grid-column: 1; }
    .entry-audio { grid-column: 2; grid-row: 1 / span 3; align-self: start; }
  }
</style>
