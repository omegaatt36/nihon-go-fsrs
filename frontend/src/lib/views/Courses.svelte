<script lang="ts">
  import { app } from '../controller.svelte';
  import type { CoursesData } from '../models';

  let { data }: { data: CoursesData } = $props();

  let text = $state('');
  $effect.pre(() => { text = data.Data ?? ''; });

  const EXAMPLE = $derived(`{
  "book": ${JSON.stringify(app.t('courses.example.book'))},
  "lesson": 1,
  "title": ${JSON.stringify(app.t('courses.example.lessonTitle'))},
  "words": [
    { "ja": "私", "kana": "わたし", "zh": ${JSON.stringify(app.t('courses.example.meaning1'))}, "pos": ${JSON.stringify(app.t('courses.example.pos1'))} },
    { "ja": "学生", "kana": "がくせい", "zh": ${JSON.stringify(app.t('courses.example.meaning2'))}, "pos": ${JSON.stringify(app.t('courses.example.pos2'))} }
  ],
  "examples": [
    { "ja": "私は学生です。", "zh": ${JSON.stringify(app.t('courses.example.exMeaning'))} }
  ]
}`);

  const TABLE_EXAMPLE = $derived([
    'book,lesson,title,type,ja,kana,zh,pos',
    `${app.t('courses.example.book')},1,${app.t('courses.example.lessonTitle')},word,私,わたし,${app.t('courses.example.meaning1')},${app.t('courses.example.pos1')}`,
    `${app.t('courses.example.book')},1,,example,私は学生です。,,${app.t('courses.example.exMeaning')},`,
  ].join('\n'));

  async function pick(event: Event): Promise<void> {
    const file = (event.currentTarget as HTMLInputElement).files?.[0];
    if (file) text = await file.text();
  }
</script>

<h2>{app.t('courses.title')}</h2>

{#if data.Error}<p class="notice bad" role="alert">{data.Error}</p>{/if}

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
    <label class="field">{app.t('courses.importPickFile')}<input type="file" accept=".json,.csv,.tsv,application/json,text/csv,text/tab-separated-values" onchange={pick} /></label>
    <label class="field">{app.t('courses.importPaste')}<textarea name="data" rows="8" spellcheck="false" bind:value={text} required></textarea></label>
    <button class="btn primary block" disabled={app.pending || !text.trim()}>{app.t('courses.importSubmit')}</button>
    <p class="hint">{app.t('courses.importHint')}</p>
  </form>
{/if}

<details class="card">
  <summary>{app.t('courses.formatSummary')}</summary>
  <p class="hint">{app.t('courses.formatBody')}</p>
  <pre class="code">{EXAMPLE}</pre>
  <p class="hint">{app.t('courses.formatFooterBefore')}<code>{'{ "book": "…", "lessons": [ ... ] }'}</code>{app.t('courses.formatFooterAfter')}</p>
  <p class="hint">{app.t('courses.formatTable')}</p>
  <pre class="code">{TABLE_EXAMPLE}</pre>
</details>
