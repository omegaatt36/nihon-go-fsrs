<script lang="ts">
  import { app } from '../controller.svelte';
  import type { MessageKey } from '../i18n';
  import type { CoursesData } from '../models';

  let { data }: { data: CoursesData } = $props();

  let text = $state('');
  $effect.pre(() => { text = data.Data ?? ''; });

  let errorNotice: HTMLElement | undefined = $state();
  $effect(() => {
    if (data.Error) errorNotice?.scrollIntoView({ block: 'center' });
  });

  const of = $derived(app.config?.Language?.CourseSample);
  const sample = $derived({
    book: app.t('courses.example.book'),
    lesson: 1,
    title: app.t('courses.example.lessonTitle'),
    words: [
      { ja: of?.I.Text, kana: of?.I.Reading, zh: app.t('courses.example.meaning1'), pos: app.t('courses.example.pos1') },
      { ja: of?.Student.Text, kana: of?.Student.Reading, zh: app.t('courses.example.meaning2'), pos: app.t('courses.example.pos2') },
      { ja: of?.Book.Text, kana: of?.Book.Reading, zh: app.t('courses.example.meaning3'), pos: app.t('courses.example.pos2') },
      { ja: of?.Water.Text, kana: of?.Water.Reading, zh: app.t('courses.example.meaning4'), pos: app.t('courses.example.pos2') },
    ],
    examples: [{ ja: of?.IAmAStudent, zh: app.t('courses.example.exMeaning') }],
    dialogue: [
      { speaker: 'A', ja: of?.AreYouAStudent, zh: app.t('courses.example.dialogue1') },
      { speaker: 'B', ja: of?.YesIAm, zh: app.t('courses.example.dialogue2') },
    ],
  });

  function tableExample(separator: string): string {
    const { book, lesson, title, words, examples, dialogue } = sample;
    return [
      ['book', 'lesson', 'title', 'type', 'ja', 'kana', 'zh', 'pos', 'speaker'],
      ...words.map(w => [book, lesson, title, 'word', w.ja, w.kana, w.zh, w.pos, '']),
      ...examples.map(e => [book, lesson, title, 'example', e.ja, '', e.zh, '', '']),
      ...dialogue.map(d => [book, lesson, title, 'dialogue', d.ja, '', d.zh, '', d.speaker]),
    ].map(row => row.map(cell => String(cell).includes(separator) ? `"${cell}"` : cell).join(separator)).join('\n');
  }

  async function pick(event: Event): Promise<void> {
    const file = (event.currentTarget as HTMLInputElement).files?.[0];
    if (file) text = await file.text();
  }
</script>

<h2>{app.t('courses.title')}</h2>

<div class="list">
  {#each data.Courses ?? [] as course}
    <div class="book">
      <button class="book-link" onclick={() => app.go(`/ui/course?id=${course.ID}`)}>
        <span class="word-main"><strong>{course.Title}</strong></span>
        <small class="muted">{app.t('courses.meta', { lessons: course.Lessons, entries: course.Entries, matched: course.Matched, current: course.CurrentLesson })}</small>
        {#if course.Map?.length}<small class="map-head">{app.t('courses.map.summary', { done: course.Done, total: course.Map.length })}</small>{/if}
      </button>
      {#if course.Map?.length}
        <div class="map" role="group" aria-label={app.t('courses.map.aria', { title: course.Title })}>
          {#each course.Map as cell}
            <button class="cell {cell.State}" class:current={cell.Current}
              onclick={() => app.go(`/ui/course?id=${course.ID}&lesson=${cell.Number}`)}
              style:--known={cell.Words ? cell.Known / cell.Words : 0}
              aria-label={app.t('courses.map.cell', { lesson: cell.Number, state: app.t(`courses.map.state.${cell.State}` as MessageKey), known: cell.Known, words: cell.Words }) + (cell.Current ? app.t('courses.map.currentSuffix') : '')}
              title={cell.Title || undefined}>{cell.State === 'done' ? '✓' : cell.Number}</button>
          {/each}
        </div>
      {/if}
    </div>
  {:else}
    <p class="muted">{app.t('courses.empty')}</p>
  {/each}
</div>

{#if data.Guest}
  <p class="notice">{app.t('courses.guestNotice')}</p>
{:else}
  <form class="card" onsubmit={(event) => app.submitForm(event, '/ui/courses/import')}>
    <h3>{app.t('courses.importTitle')}</h3>
    <p class="hint">{app.t('course.minWordsHint')}</p>
    <label class="field">{app.t('courses.importPickFile')}<input type="file" accept=".json,.csv,.tsv,application/json,text/csv,text/tab-separated-values" onchange={pick} /></label>
    {#if data.Error && text === data.Data}
      <p class="notice bad" id="course-error" role="alert" bind:this={errorNotice}>{data.Error}</p>
    {/if}
    <label class="field">{app.t('courses.importPaste')}<textarea name="data" rows="8" aria-invalid={!!data.Error && text === data.Data} aria-describedby={data.Error && text === data.Data ? 'course-error' : undefined} spellcheck="false" bind:value={text} required></textarea></label>
    <button class="btn primary block" disabled={app.pending || !text.trim()}>{app.t('courses.importSubmit')}</button>
    <p class="hint">{app.t('courses.importHint')}</p>
  </form>
{/if}

<details class="card">
  <summary>{app.t('courses.formatSummary')}</summary>
  <p class="hint">{app.t('courses.formatBody')}{#if app.courseWordKind === 'vocab'} {app.t('courses.formatCatalog')}{/if}</p>
  <h3>JSON</h3>
  <pre class="code">{JSON.stringify(sample, null, 2)}</pre>
  <p class="hint">{app.t('courses.formatFooterBefore')}<code>{'{ "book": "…", "lessons": [ ... ] }'}</code>{app.t('courses.formatFooterAfter')}</p>
  <p class="hint">{app.t('courses.formatTable')}</p>
  <h3>CSV</h3>
  <pre class="code">{tableExample(',')}</pre>
  <h3>TSV</h3>
  <pre class="code">{tableExample('\t')}</pre>
</details>

<style>
  .book { border: 1px solid var(--line); border-radius: var(--radius-control); background: var(--surface); }
  .book-link { display: grid; gap: var(--space-1); width: 100%; min-height: var(--target); padding: var(--space-3) var(--space-4); text-align: left; border: 0; background: transparent; cursor: pointer; }
  .map-head { color: var(--ink-2); }
  .map { display: grid; grid-template-columns: repeat(auto-fill, minmax(var(--target), 1fr)); gap: var(--space-1); padding: 0 var(--space-4) var(--space-3); }
  .cell { padding: 0; border: 0; cursor: pointer; display: grid; place-items: center; aspect-ratio: 1; border-radius: var(--radius-control); font-size: var(--text-caption); font-weight: 700; font-variant-numeric: tabular-nums; color: var(--ink-2); background: var(--surface-2); }
  .cell.started { background: linear-gradient(to top, var(--accent-soft) calc(var(--known) * 100%), var(--surface-2) 0); color: inherit; }
  .cell.done { background: var(--good-soft); color: var(--good); }
  .cell.current:not(:focus-visible) { outline: 2px solid var(--accent); outline-offset: -2px; color: inherit; }
</style>
