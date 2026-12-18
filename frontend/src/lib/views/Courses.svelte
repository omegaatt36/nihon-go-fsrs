<script lang="ts">
  import { app } from '../controller.svelte';
  import type { CoursesData } from '../models';

  let { data }: { data: CoursesData } = $props();

  let text = $state('');
  $effect.pre(() => { text = data.Data ?? ''; });

  let errorNotice: HTMLElement | undefined = $state();
  $effect(() => {
    if (data.Error) errorNotice?.scrollIntoView({ block: 'center' });
  });

  const sample = $derived({
    book: app.t('courses.example.book'),
    lesson: 1,
    title: app.t('courses.example.lessonTitle'),
    words: [
      { ja: '私', kana: 'わたし', zh: app.t('courses.example.meaning1'), pos: app.t('courses.example.pos1') },
      { ja: '学生', kana: 'がくせい', zh: app.t('courses.example.meaning2'), pos: app.t('courses.example.pos2') },
      { ja: '本', kana: 'ほん', zh: app.t('courses.example.meaning3'), pos: app.t('courses.example.pos2') },
      { ja: '水', kana: 'みず', zh: app.t('courses.example.meaning4'), pos: app.t('courses.example.pos2') },
    ],
    examples: [{ ja: '私は学生です。', zh: app.t('courses.example.exMeaning') }],
    dialogue: [
      { speaker: 'A', ja: '学生ですか。', zh: app.t('courses.example.dialogue1') },
      { speaker: 'B', ja: 'はい、学生です。', zh: app.t('courses.example.dialogue2') },
    ],
  });

  function tableExample(separator: string): string {
    const { book, lesson, title, words, examples, dialogue } = sample;
    return [
      ['book', 'lesson', 'title', 'type', 'ja', 'kana', 'zh', 'pos', 'speaker'],
      ...words.map(w => [book, lesson, title, 'word', w.ja, w.kana, w.zh, w.pos, '']),
      ...examples.map(e => [book, lesson, title, 'example', e.ja, '', e.zh, '', '']),
      ...dialogue.map(d => [book, lesson, title, 'dialogue', d.ja, '', d.zh, '', d.speaker]),
    ].map(row => row.join(separator)).join('\n');
  }

  async function pick(event: Event): Promise<void> {
    const file = (event.currentTarget as HTMLInputElement).files?.[0];
    if (file) text = await file.text();
  }
</script>

<h2>{app.t('courses.title')}</h2>

<div class="list">
  {#each data.Courses ?? [] as course}
    <button class="word-row" onclick={() => app.go(`/ui/course?id=${course.ID}`)}>
      <span class="word-main"><strong>{course.Title}</strong></span>
      <span class="word-meta">
        <small class="muted">{app.t('courses.meta', { lessons: course.Lessons, entries: course.Entries, matched: course.Matched, current: course.CurrentLesson })}</small>
      </span>
    </button>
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
  <p class="hint">{app.t('courses.formatBody')}</p>
  <h3>JSON</h3>
  <pre class="code">{JSON.stringify(sample, null, 2)}</pre>
  <p class="hint">{app.t('courses.formatFooterBefore')}<code>{'{ "book": "…", "lessons": [ ... ] }'}</code>{app.t('courses.formatFooterAfter')}</p>
  <p class="hint">{app.t('courses.formatTable')}</p>
  <h3>CSV</h3>
  <pre class="code">{tableExample(',')}</pre>
  <h3>TSV</h3>
  <pre class="code">{tableExample('\t')}</pre>
</details>
