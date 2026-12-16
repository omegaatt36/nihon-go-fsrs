<script lang="ts">
  import { app } from '../controller.svelte';
  import type { CourseData, CourseLesson } from '../models';

  let { data }: { data: CourseData } = $props();

  const lessons = $derived(data.Lessons ?? []);
  const current = $derived(lessons.find((l) => l.Number === data.CurrentLesson));
  const reached = $derived(lessons.filter((l) => l.Number <= data.CurrentLesson));
  const reachedMatched = $derived(reached.reduce((sum, l) => sum + l.Matched, 0));
  const reachedLearned = $derived(reached.reduce((sum, l) => sum + l.Learned, 0));
  const lessonName = (number: number, title: string) => title || app.t('course.lessonTitle', { number });
  // The sentence drill needs a translation on each sentence and four distinct ones to choose from.
  const sentenceCount = (list: CourseLesson[]) => new Set(list.flatMap((l) => (l.Examples ?? []).filter((e) => e.JA && e.ZH).map((e) => e.JA))).size;
  const reachedSentences = $derived(sentenceCount(reached));
  const reachedGrammar = $derived(reached.reduce((sum, l) => sum + (l.Grammar?.length ?? 0), 0));
  const reachedOrders = $derived(reached.reduce((sum, l) => sum + (l.Orders ?? 0), 0));
</script>

<h2>{data.Title}</h2>

{#if data.Imported}
  {@const imported = data.Imported}
  <section class="notice good">
    <p>{#if imported.Partial}{app.t('course.importedUpdatedPrefix', { lessons: (imported.Lessons ?? []).map((n) => app.t('course.lessonTitle', { number: n })).join(app.t('common.listSep')) })}{/if}{app.t('course.importedSummary', { entries: imported.Entries, drilled: imported.Matched + imported.Own })}</p>
    {#if imported.Unmatched?.length}
      <p>{app.t('course.importedUnmatched')} <span lang="ja">{imported.Unmatched.join(app.t('common.listSep'))}</span>{#if imported.Own > imported.Unmatched.length}…{/if}</p>
    {/if}
    {#if imported.Skipped > 0}<p>{app.t('course.importedSkipped', { count: imported.Skipped })}</p>{/if}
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
  <details class="card lesson" open={lesson.Number === data.CurrentLesson}>
    <summary>
      <strong>{lessonName(lesson.Number, lesson.Title)}</strong>
      <small class="muted">{app.t('course.lessonMastered', { learned: lesson.Learned, matched: lesson.Matched })}{#if lesson.CanDo.Sentences}{app.t('course.lessonUnderstood', { understood: lesson.CanDo.Understood, sentences: lesson.CanDo.Sentences })}{/if}{#if lesson.Words > lesson.Matched}{app.t('course.lessonUnmatchedCount', { count: lesson.Words - lesson.Matched })}{/if}</small>
      {#if lesson.CanDo.Done}<span class="chip good">✓ {app.t('course.lessonDone')}</span>{/if}
    </summary>
    <table>
      <tbody>
        {#each lesson.Entries ?? [] as entry}
          <tr class:unmatched={!entry.Key}>
            <td lang="ja">{entry.Word || entry.Reading}{#if entry.Learned} ✓{/if}</td>
            <td lang="ja" class="muted">{entry.Word && entry.Reading !== entry.Word ? entry.Reading : ''}</td>
            <td>{entry.Meaning}{#if entry.POS} <small class="muted">{entry.POS}</small>{/if}{#if !entry.Key} <small class="muted">{app.t('course.notDrilled')}</small>{:else if entry.Own} <small class="muted">{app.t('course.ownWord')}</small>{/if}</td>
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
            <p class="pattern" lang="ja">{point.Pattern}</p>
            <p>{point.Note}</p>
            {#if point.Examples?.length}
              {@const example = point.Examples[0]}
              <p class="muted"><span lang="ja">{example.JA}</span> <small>{example.ZH}</small></p>
            {/if}
          </div>
        {/each}
        <button class="btn block" disabled={app.pending} onclick={() => app.startCourseGrammar(data.ID, lesson.Number, true)}>{app.t('course.lessonGrammarOnly')}</button>
      </section>
    {/if}
    {#if lesson.Examples?.length}
      <ul class="examples">
        {#each lesson.Examples as example}
          <li><span lang="ja">{example.JA}</span>{#if example.Understood} <span title={app.t('course.exampleUnderstood')} aria-label={app.t('course.exampleUnderstood')}>✓</span>{/if}{#if example.ZH}<br /><small class="muted">{example.ZH}</small>{/if}</li>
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
