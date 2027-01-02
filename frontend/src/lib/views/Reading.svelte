<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import { app } from '../controller.svelte';
  import { localizedFeedWarning, localizedReadingSource } from '../i18n';
  import type { ReadingData } from '../models';
  import { MAX_SUBTITLE_BYTES, readSubtitles, subtitleTitle, type SubtitleProblem } from '../subtitles';
  import StudyWord from '../components/StudyWord.svelte';
  import type { ReadingWord } from '../models';
  import ReadingArticle from './ReadingArticle.svelte';

  let { data }: { data: ReadingData } = $props();
  let category = $state('all');
  const date = (value: string) => new Date(value).toLocaleDateString(app.locale);
  const dateTime = (value: string) => new Date(value).toLocaleString(app.locale);
  const japanese = $derived(app.targetLang === 'ja');
  const own = $derived(data.Feed.Source.ID === 'own');
  const MAX_TEXT = 20000;
  const MAX_TEXTS = 50;
  let text = $state('');
  let title = $state('');
  const length = $derived([...text].length);
  let imported = $state<{ title: string; lines: number } | null>(null);
  let importProblem = $state<SubtitleProblem | ''>('');
  async function pickSubtitles(event: Event): Promise<void> {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    const result = file.size > MAX_SUBTITLE_BYTES ? { problem: 'tooLarge' as const } : readSubtitles(new Uint8Array(await file.arrayBuffer()));
    input.value = '';
    if ('problem' in result) { importProblem = result.problem; return; }
    importProblem = '';
    text = result.lines.join('\n');
    if (!title || title === imported?.title) title = subtitleTitle(file.name);
    imported = { title, lines: result.lines.length };
  }
  async function save(event: SubmitEvent): Promise<void> {
    if (!(await app.saveText(event))) return;
    text = title = '';
    imported = null;
  }
  let writing = $state(false);
  async function writeStory(): Promise<void> {
    writing = true;
    try { await app.writeStory(); } finally { writing = false; }
  }
  // svelte-ignore state_referenced_locally -- the page is built anew on every visit
  let studied = $state<ReadingWord[]>([...(data.Study?.Words ?? [])]);
  const graded = $derived(data.Feed.Source.Graded);
  const currentSource = $derived(localizedReadingSource(data.Feed.Source, app.locale, app.targetLang));
  const articles = $derived(category === 'all' ? data.Feed.Articles : data.Feed.Articles.filter((a) => /科学|技術|テクノロジー|\b(?:IT|AI)\b|ロボット|宇宙|デジタル/i.test([a.Title, ...(a.Categories ?? [])].join(' '))));
</script>

{#if data.Feed.Warning}<p class="notice" role="status">{localizedFeedWarning(data.Feed.Warning, app.locale)} {data.Feed.Stale ? app.t('reading.staleNote') : ''}</p>{/if}
{#if data.Article}
  {#key `${data.Feed.Source.ID}:${data.Article.ID}:${data.Article.Revision}`}
    <ReadingArticle vocabulary={data.Known?.[data.Article.ID]} frequent={data.Frequent} daily={data.DailyShadow} scheduled={data.ShadowEnabled} due={data.ShadowDue?.[data.Article.ID] ?? []} review={data.ReviewShadow} article={data.Article} study={!!data.Study} sentenceAudio={data.SentenceAudio ?? []} source={data.Feed.Source} aiAllowed={data.AIAllowed} />
  {/key}
  {#if own}
    {@const article = data.Article}
    <button class="btn block danger" disabled={app.pending} onclick={() => app.deleteText(article.ID, article.Title)}>{app.t('reading.own.delete')}</button>
  {/if}
{:else}
  <h2>{app.t('reading.title')}</h2>
  <p class="muted center">{own ? app.t(japanese ? 'reading.subtitleOwn' : 'reading.subtitleOwnPlain') : graded ? app.t('reading.subtitleGraded') : app.t('reading.subtitleNews')}</p>
  {#if data.Sources.length > 1}<nav class="source-tabs" aria-label={app.t('reading.sourcesAria')}>
    {#each data.Sources as source}
      <button class="btn" class:on={source.ID === data.Feed.Source.ID} aria-pressed={source.ID === data.Feed.Source.ID} disabled={app.pending} onclick={() => { category = 'all'; void app.go(`/ui/reading?source=${source.ID}`); }}>{localizedReadingSource(source, app.locale, app.targetLang).name}</button>
    {/each}
  </nav>{/if}
  <p class="hint">{currentSource.notice}</p>
  {#if data.Known && Object.keys(data.Known).length}<p class="hint">{app.t('reading.knownHint')}</p>{/if}
  {#if !graded}
    <label class="field">{app.t('reading.topic')}
      <select bind:value={category}><option value="all">{app.t('reading.topicAll')}</option><option value="science">{app.t('reading.topicScience')}</option></select>
    </label>
  {/if}
  {#each articles as article}
    {@const due = data.ShadowDue?.[article.ID]?.length ?? 0}
    {@const categories = app.locale === 'en' && article.CategoriesEN?.length ? article.CategoriesEN : (article.Categories ?? [])}
    <button class="card article-link" disabled={app.pending} onclick={() => app.go(`/ui/reading?source=${data.Feed.Source.ID}&id=${article.ID}`)}>
      <span class="hint">{article.Lesson ? app.t('reading.article.lessonLevel', { lesson: article.Lesson }) : date(article.Published)} · {app.t('reading.article.minutes', { minutes: article.Minutes })}{#if article.ByAI} · {app.t('reading.story.chip')}{/if}</span>
      <strong lang={app.targetLang}>{article.Title}</strong>
      <span class="hint">{categories.slice(0, 3).join(' · ')}</span>
      {#if data.Known?.[article.ID]}
        {@const known = data.Known[article.ID]}
        {#if known.Readable}<span class="chip good known"><Icon name="check" />{app.t('reading.known.readable', { pct: known.Pct })}</span>
        {:else}<span class="hint">{app.t('reading.known.share', { pct: known.Pct })}</span>{/if}
        {#if (article.SavedPct ?? known.Pct) < known.Pct}<span class="hint">{app.t('reading.known.since', { pct: article.SavedPct ?? 0 })}</span>{/if}
      {/if}
    </button>
    {#if due}
      <button class="btn" disabled={app.pending} onclick={() => app.go(`/ui/reading?source=${data.Feed.Source.ID}&id=${article.ID}&shadow=due`)}>{app.t('shadowing.due', { n: due })}</button>
    {/if}
  {:else}
    <p class="muted center empty">{own ? app.t('reading.own.empty') : category === 'science' ? app.t('reading.emptyScience') : app.t('reading.emptyAll')}</p>
  {/each}
  {#if data.Story}
    {@const short = data.Story.Needed - data.Story.Words}
    <section class="card">
      <h3>{app.t('reading.story.title')}</h3>
      {#if short > 0}
        <p>{app.t('reading.story.tooFew', { needed: data.Story.Needed, count: data.Story.Words })}</p>
      {:else}
        <button class="btn primary block" disabled={app.pending} onclick={writeStory}>{app.t(writing ? 'reading.story.writing' : 'reading.story.write')}</button>
      {/if}
      <p class="hint">{app.t('reading.story.hint')}</p>
    </section>
  {/if}
  {#if own}
    <form class="card" onsubmit={save}>
      <h3>{app.t('reading.own.add')}</h3>
      {#if japanese}
        <label class="field">{app.t('reading.own.subtitles')}<input type="file" onchange={pickSubtitles} /></label>
        <p class="hint">{app.t('reading.own.subtitlesHint')}</p>
      {/if}
      {#if importProblem}<p class="notice bad" role="alert">{app.t(`reading.own.subtitles.${importProblem}`)}</p>
      {:else if imported && text}<p class="notice" role="status">{app.t('reading.own.subtitlesRead', { count: imported.lines })}</p>{/if}
      <label class="field">{app.t('reading.own.titleField')}<input name="title" maxlength="80" lang={app.targetLang} autocomplete="off" bind:value={title} /></label>
      <label class="field">{app.t('reading.own.text')}<textarea name="text" rows="8" lang={app.targetLang} spellcheck="false" bind:value={text} required></textarea></label>
      <p class="hint">{app.t('reading.tutor.charCount', { count: length, max: MAX_TEXT })}{length > MAX_TEXT ? app.t('reading.own.overLimit') : ''}</p>
      <button class="btn primary block" disabled={app.pending || !text.trim() || length > MAX_TEXT}>{app.t('reading.own.save')}</button>
      <p class="hint">{app.t('reading.own.hint', { limit: MAX_TEXTS })}</p>
    </form>
  {/if}
  {#if studied.length}
    <section class="card">
      <h3>{app.t('reading.study.title', { count: studied.filter((word) => word.Own).length })}</h3>
      <p class="hint">{app.t('reading.study.hint')}</p>
      <div class="list">
        {#each studied as word, i (word.Text)}
          {#if word.Own}<StudyWord {word} onchange={(changed) => { studied[i] = changed; }} />{/if}
        {/each}
      </div>
    </section>
  {/if}
  {#if !graded}
    <button class="btn block" disabled={app.pending} onclick={() => app.go(`/ui/reading?source=${data.Feed.Source.ID}`)}>{app.t('reading.reload')}</button>
  {/if}
  {#if !data.Feed.FetchedAt.startsWith('0001-')}
    <p class="hint center">{app.t('reading.fetchedAt', { time: dateTime(data.Feed.FetchedAt) })}</p>
  {/if}
{/if}

<style>
  .source-tabs { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: var(--space-4) 0; }
  .source-tabs .btn { flex: 1; }
  .article-link { display: grid; gap: var(--space-2); width: 100%; text-align: left; color: var(--ink); cursor: pointer; }
  .article-link strong { font-size: var(--text-heading); line-height: 1.8; overflow-wrap: anywhere; }
  .empty { padding: var(--space-6) 0; }
  .known { justify-self: start; --icon-size: 1rem; gap: var(--space-1); }
</style>
