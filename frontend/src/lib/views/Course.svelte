<script lang="ts">
  import { app } from '../controller.svelte';
  import type { CourseData, CourseLesson } from '../models';

  let { data }: { data: CourseData } = $props();

  const lessons = $derived(data.Lessons ?? []);
  const current = $derived(lessons.find((l) => l.Number === data.CurrentLesson));
  const reached = $derived(lessons.filter((l) => l.Number <= data.CurrentLesson));
  const reachedMatched = $derived(reached.reduce((sum, l) => sum + l.Matched, 0));
  const reachedLearned = $derived(reached.reduce((sum, l) => sum + l.Learned, 0));
  const lessonName = (number: number, title: string) => title || `第 ${number} 課`;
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
    <p>{#if imported.Partial}已更新{(imported.Lessons ?? []).map((n) => `第 ${n} 課`).join('、')}：{/if}匯入 {imported.Entries} 個字，其中 {imported.Matched} 個對到 JLPT 單字表，可以出題。</p>
    {#if imported.Unmatched?.length}
      <p>沒對到的字會列在課次裡，但不會出題：<span lang="ja">{imported.Unmatched.join('、')}</span>{#if imported.Entries - imported.Matched > imported.Unmatched.length}…{/if}</p>
    {/if}
  </section>
{/if}

<section class="card">
  <form class="current" onsubmit={(event) => app.submitForm(event, '/ui/course/current')}>
    <input type="hidden" name="id" value={data.ID} />
    <label class="field">目前上到
      <select name="lesson" value={data.CurrentLesson}>
        {#each lessons as lesson}<option value={lesson.Number}>{lessonName(lesson.Number, lesson.Title)}</option>{/each}
      </select>
    </label>
    <button class="btn block" disabled={app.pending}>儲存進度</button>
  </form>
  <p class="hint">到{current ? lessonName(current.Number, current.Title) : `第 ${data.CurrentLesson} 課`}為止，可練習的 {reachedMatched} 個字裡已熟練 {reachedLearned} 個。</p>
  <button class="btn primary block" disabled={app.pending || reachedMatched < 4} onclick={() => app.startCourse(data.ID, data.CurrentLesson)}>複習到這一課</button>
  {#if reachedMatched < 4}<p class="hint">至少要有 4 個可練習的字才能出題。</p>{/if}
  {#if reachedSentences >= 4}
    <button class="btn block" disabled={app.pending} onclick={() => app.startCourseSentences(data.ID, data.CurrentLesson)}>練習到這一課的例句（{reachedSentences} 句）</button>
  {/if}
  {#if reachedGrammar > 0}
    <button class="btn block" disabled={app.pending} onclick={() => app.startCourseGrammar(data.ID, data.CurrentLesson)}>練習到這一課的文法（{reachedGrammar} 個）</button>
  {/if}
  {#if reachedOrders > 0}
    <button class="btn block" disabled={app.pending} onclick={() => app.startCourseOrder(data.ID, data.CurrentLesson)}>排到這一課的例句語序（{reachedOrders} 句）</button>
  {/if}
</section>

{#each lessons as lesson}
  <details class="card lesson" open={lesson.Number === data.CurrentLesson}>
    <summary>
      <strong>{lessonName(lesson.Number, lesson.Title)}</strong>
      <small class="muted">熟練 {lesson.Learned} / {lesson.Matched}{#if lesson.Words > lesson.Matched} · {lesson.Words - lesson.Matched} 字未對到{/if}</small>
    </summary>
    <table>
      <tbody>
        {#each lesson.Entries ?? [] as entry}
          <tr class:unmatched={!entry.Key}>
            <td lang="ja">{entry.Word || entry.Reading}{#if entry.Learned} ✓{/if}</td>
            <td lang="ja" class="muted">{entry.Word && entry.Reading !== entry.Word ? entry.Reading : ''}</td>
            <td>{entry.Meaning}{#if entry.POS} <small class="muted">{entry.POS}</small>{/if}{#if !entry.Key} <small class="muted">（不出題）</small>{/if}</td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#if lesson.Grammar?.length}
      <section class="grammar">
        <h3>文法</h3>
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
        <button class="btn block" disabled={app.pending} onclick={() => app.startCourseGrammar(data.ID, lesson.Number, true)}>只練這一課的文法</button>
      </section>
    {/if}
    {#if lesson.Examples?.length}
      <ul class="examples">
        {#each lesson.Examples as example}
          <li><span lang="ja">{example.JA}</span>{#if example.ZH}<br /><small class="muted">{example.ZH}</small>{/if}</li>
        {/each}
      </ul>
    {/if}
    <button class="btn block" disabled={app.pending || lesson.Matched < 4} onclick={() => app.startCourse(data.ID, lesson.Number, true)}>只練這一課</button>
    {#if sentenceCount([lesson]) >= 4}
      <button class="btn block" disabled={app.pending} onclick={() => app.startCourseSentences(data.ID, lesson.Number, true)}>只練這一課的例句</button>
    {/if}
    {#if lesson.Orders}
      <button class="btn block" disabled={app.pending} onclick={() => app.startCourseOrder(data.ID, lesson.Number, true)}>只排這一課的例句語序</button>
    {/if}
  </details>
{/each}

<button class="btn block danger" disabled={app.pending} onclick={() => app.deleteCourse(data.ID, data.Title)}>刪除這本課本</button>
