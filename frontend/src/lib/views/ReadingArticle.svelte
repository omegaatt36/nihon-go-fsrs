<script lang="ts">
  import { onMount, onDestroy, tick } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import { APIError, api, userMessage } from '../api';
  import { app } from '../controller.svelte';
  import { htmlLang, localizedReadingSource } from '../i18n';
  import { difficult, rateSentence, startRound, type Rating, type Round } from '../shadow-round';
  import StudyWord from '../components/StudyWord.svelte';
  import Shadowing from '../components/Shadowing.svelte';
  import Gloss from '../components/Gloss.svelte';
  import Ruby from '../components/Ruby.svelte';
  import type { KnownWords, ReadingArticle, ReadingSource, ReadingWord } from '../models';
  import { loadReadingProgress, saveReadingProgress } from '../reading-progress';

  let { article, sentenceAudio = [], source, aiAllowed, scheduled, due, review, daily, vocabulary, frequent: frequentWords = [], study = false }: { study?: boolean; vocabulary?: KnownWords; frequent?: ReadingWord[]; daily: number[] | null; scheduled: boolean; due: number[]; review: boolean; article: ReadingArticle; sentenceAudio?: string[]; source: ReadingSource; aiAllowed: boolean } = $props();
  const japanese = $derived(app.targetLang === 'ja');
  const sentences = $derived(article.Sentences ?? []);
  const sourceInfo = $derived(localizedReadingSource(source, app.locale, app.targetLang));
  let round = $state<Round | null>(null);
  let turn = $state(0);

  async function advance(next: Round) {
    round = next;
    turn++;
    const index = next.queue[0];
    if (index === undefined) return;
    select(index);
    await tick();
    if (!disposed && round?.queue[0] === index) app.play(sentenceAudio[index] ?? '', sentences[index].map(s => s.Text).join(''));
  }

  let saving = $state(false);
  let failed = $state('');
  let staleGrade = $state(false);
  let pendingGrade = $state<{ rating: Rating; id: string } | null>(null);
  let reviewed = $state<number[]>([]);
  const remaining = $derived(due.filter(i => !reviewed.includes(i)));

  function reviewDue() {
    void advance({ queue: [...remaining], ratings: Array(sentences.length).fill(null) });
  }

  async function rate(rating: Rating) {
    if (!round || saving || staleGrade) return;
    if (scheduled) {
      pendingGrade ??= { rating, id: crypto.randomUUID() };
      saving = true;
      failed = '';
      try {
        const result = await api('/ui/reading/shadow', new URLSearchParams({
          article: article.ID, revision: article.Revision, sentence: String(selected),
          rating: pendingGrade.rating, attempt: pendingGrade.id,
        }));
        if (result.view !== 'shadow_saved') throw new Error('unexpected shadow response');
      } catch (err) {
        if (disposed) return;
        if (err instanceof APIError && err.status === 409) staleGrade = true;
        else failed = userMessage(err, app.locale);
        return;
      } finally { saving = false; }
      if (disposed) return;
      reviewed.push(selected);
      pendingGrade = null;
    }
    await advance(rateSentence(round, rating));
  }

  let selected = $state(0);
  const PAGE = 20;
  const pages = $derived(Math.ceil(sentences.length / PAGE));
  const page = $derived(Math.floor(selected / PAGE));
  const shown = $derived(sentences.slice(page * PAGE, (page + 1) * PAGE));
  let textTop = $state<HTMLElement>();
  function turnPage(to: number): void {
    select(to * PAGE);
    textTop?.scrollIntoView();
  }
  let ruby = $state(true);
  let showTranslation = $state(false);
  const translations = $derived(
    app.locale === 'en' && article.TranslationsEN?.length
      ? article.TranslationsEN
      : (article.Translations ?? []),
  );
  let completed = $state(false);
  let saved = $state(true);
  const maxQuestionLength = 500;
  let question = $state('');
  const questionLength = $derived([...question].length);
  let asking = $state(false);
  let error = $state('');
  let revisionError = $state('');
  let pendingSentence = $state<number | null>(null);
  let failedQuestion = $state('');
  let answers = $state<Record<number, { question: string; answer: string }[]>>({});
  let words = $state<Record<number, ReadingWord[]>>({});
  // svelte-ignore state_referenced_locally -- the reader is built anew for another article
  let frequent = $state(frequentWords.map((word) => ({ ...word })));
  const frequentNew = $derived(frequent.filter((word) => word.State === 'new').length);
  let lookingUp = $state<number | null>(null);
  let wordsError = $state('');
  let marking = $state(false);
  let changed = $state<KnownWords | null>(null);
  const passage = $derived(changed ?? vocabulary);
  const queued = $derived(passage?.Next?.length ?? 0);
  let passageError = $state('');
  let account = '';
  let mounted = false;
  let disposed = false;

  onMount(() => {
    account = app.config?.UserID ?? '';
    try {
      const progress = loadReadingProgress(localStorage, account, source.ID, article.ID, sentences.length);
      selected = progress.sentence;
      ruby = progress.ruby;
      completed = progress.completed;
    } catch { saved = false; }
    mounted = true;
    if (typeof MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia) {
      if (daily?.length) void advance({ queue: [...daily], ratings: Array(sentences.length).fill(null) });
      else if (review && remaining.length) reviewDue();
    }
  });
  onDestroy(() => { disposed = true; });

  function save(): void {
    if (!mounted) return;
    try { saved = saveReadingProgress(localStorage, account, source.ID, article.ID, { sentence: selected, completed, ruby }); }
    catch { saved = false; }
  }

  function select(index: number): void {
    selected = index;
    error = '';
    failedQuestion = '';
    wordsError = '';
    save();
  }

  async function lookUp(): Promise<void> {
    const index = selected;
    const text = sentences[index]?.map((s) => s.Text).join('') ?? '';
    if (lookingUp !== null || !text.trim()) return;
    lookingUp = index;
    wordsError = '';
    try {
      const response = await api(`/ui/reading/words?${new URLSearchParams({ text })}`);
      if (disposed) return;
      if (response.view !== 'reading_words') throw new Error('unexpected reading words');
      words[index] = response.data.Words ?? [];
    } catch (err) {
      if (!disposed && selected === index) wordsError = userMessage(err, app.locale);
    }
    finally { if (!disposed) lookingUp = null; }
  }

  function restudy(before: ReadingWord, after: ReadingWord): void {
    for (const sentence of Object.values(words)) {
      sentence.forEach((same, i) => { if (same.Text === before.Text) sentence[i] = { ...after, Surface: same.Surface }; });
    }
  }

  async function learnNext(word: ReadingWord): Promise<void> {
    if (marking) return;
    marking = true;
    const inFrequent = !!word.Count;
    if (inFrequent) passageError = ''; else wordsError = '';
    const index = selected;
    const add = word.State === 'new';
    try {
      const response = await api('/ui/browse/item/mark', new URLSearchParams({ key: word.Key, mark: add ? 'next' : 'unmark' }));
      if (disposed) return;
      if (response.view !== 'browse_item') throw new Error('unexpected mark response');
      for (const same of [...frequent, ...Object.values(words).flat()]) {
        if (same.Key === word.Key) same.State = add ? 'next' : 'new';
      }
      if (passage) {
        const next = (passage.Next ?? []).filter((k) => k !== word.Key);
        changed = { ...passage, New: Math.max(0, passage.New + (add ? -1 : 1)), Next: add ? [...next, word.Key] : next };
      }
    } catch (err) {
      if (disposed) return;
      if (inFrequent) passageError = userMessage(err, app.locale);
      else if (selected === index) wordsError = userMessage(err, app.locale);
    }
    finally { if (!disposed) marking = false; }
  }

  async function learnPassage(add: boolean, which: 'all' | 'frequent' = 'all'): Promise<void> {
    if (marking) return;
    marking = true;
    passageError = '';
    try {
      const response = await api('/ui/reading/learn-next', new URLSearchParams({ source: source.ID, id: article.ID, mark: add ? 'next' : 'unmark', words: which }));
      if (disposed) return;
      if (response.view !== 'reading_vocabulary') throw new Error('unexpected reading vocabulary');
      changed = response.data;
      const next = new Set(response.data.Next);
      for (const word of [...frequent, ...Object.values(words).flat()]) {
        if (word.State === 'new' || word.State === 'next') word.State = next.has(word.Key) ? 'next' : 'new';
      }
    } catch (err) {
      if (!disposed) passageError = userMessage(err, app.locale);
    }
    finally { if (!disposed) marking = false; }
  }

  async function ask(value = question): Promise<void> {
    const submitted = value.trim();
    if (asking || revisionError || !submitted || [...submitted].length > maxQuestionLength) return;
    const index = selected;
    pendingSentence = index;
    asking = true;
    error = '';
    try {
      const response = await api('/ui/reading/ask', new URLSearchParams({
        source: source.ID, id: article.ID, revision: article.Revision, sentence: String(index), question: submitted,
      }));
      if (disposed) return;
      if (response.view !== 'reading_answer') throw new Error('unexpected reading answer');
      answers[index] = [...(answers[index] ?? []), { question: submitted, answer: response.data.Answer }];
      if (selected === index && question.trim() === submitted) question = '';
    } catch (err) {
      if (disposed) return;
      if (err instanceof APIError && err.status === 409) revisionError = userMessage(err, app.locale);
      else if (selected === index) { error = userMessage(err, app.locale); failedQuestion = submitted; }
    }
    finally { if (!disposed) { asking = false; pendingSentence = null; } }
  }

  async function reloadArticle(): Promise<void> {
    const query = new URLSearchParams({ source: source.ID, id: article.ID });
    if (await app.go(`/ui/reading?${query}`) && !disposed) {
      revisionError = '';
      staleGrade = false;
      pendingGrade = null;
      failed = '';
    }
  }
</script>

{#snippet wordText(word: ReadingWord)}
    <span class="word-main">
      <strong lang={app.targetLang}>{word.Text || word.Reading}</strong>
      {#if word.Reading && word.Reading !== word.Text}<small lang={app.targetLang} class="muted">{word.Reading}</small>{/if}
      {#if word.Surface !== word.Text && word.Surface !== word.Reading}<small lang={app.targetLang} class="muted">{app.t('reading.lookup.inText', { surface: word.Surface })}</small>{/if}
    </span>
    <span class="word-sum"><Gloss text={word.Summary} inline /></span>
    <span class="word-meta">{#if word.Level}<span class="chip">{word.Level}</span>{/if}{#if word.Count}<small class="muted">{app.t('reading.frequent.count', { count: word.Count })}</small>{/if}{#if word.State === 'met'}<small class="muted">{app.t('reading.lookup.met')}</small>{/if}</span>
{/snippet}

{#snippet wordRow(word: ReadingWord)}
  <div class="lookup-word">
  <button class="word-row" disabled={app.pending} onclick={() => app.go(word.DetailHref)}>{@render wordText(word)}</button>
  {#if word.State === 'new' || word.State === 'next'}
    <button class="btn" class:on={word.State === 'next'} aria-pressed={word.State === 'next'} aria-label={app.t('reading.lookup.learnNextAria', { word: word.Text || word.Reading })} disabled={marking} onclick={() => learnNext(word)}>{#if word.State === 'next'}<Icon name="check" />{/if}{app.t(word.State === 'next' ? 'reading.lookup.queued' : 'reading.lookup.learnNext')}</button>
  {/if}
  </div>
{/snippet}

<header class="article-head">
  <p class="hint">{sourceInfo.name} · {article.Lesson ? app.t('reading.article.lessonLevel', { lesson: article.Lesson }) : new Date(article.Published).toLocaleDateString(app.locale)} · {app.t('reading.article.minutes', { minutes: article.Minutes })}</p>
  <h2 lang={app.targetLang}>{article.Title}</h2>
  {#if article.ByAI}<p class="hint">{app.t('reading.story.byAI')}</p>{/if}
  {#if article.Authors.length}<p class="hint">{app.t('reading.article.authors', { authors: article.Authors.join(app.t('common.listSep')) })}</p>{/if}
  <p class="hint">{#if article.URL}<a href={article.URL} target="_blank" rel="noopener noreferrer" class="external">{app.t('reading.article.originalLink')}<Icon name="external" /></a> · {/if}{#if source.ID === 'globalvoices'}<a href="https://creativecommons.org/licenses/by/3.0/" target="_blank" rel="noopener noreferrer">{sourceInfo.license}</a>{:else}{sourceInfo.license}{/if}</p>
</header>
{#if sourceInfo.notice}<p class="hint">{sourceInfo.notice}</p>{/if}
{#if japanese}<label class="toggle ruby-toggle"><span>{app.t('reading.article.showFurigana')}</span><input type="checkbox" bind:checked={ruby} onchange={save} /></label>{/if}
{#if translations.length}<label class="toggle ruby-toggle"><span>{app.t('reading.article.showTranslation')}</span><input type="checkbox" bind:checked={showTranslation} /></label>{/if}
{#if !round}
{#if frequent.length}
  <section class="card frequent">
    <h3>{app.t('reading.frequent.title')}</h3>
    <p class="hint">{app.t('reading.frequent.hint')}</p>
    {#if frequentNew}
      <button class="btn primary block" disabled={marking} onclick={() => learnPassage(true, 'frequent')}>{app.t('reading.frequent.learn', { count: frequentNew })}</button>
    {:else}
      <p role="status">{app.t('reading.frequent.queued')}</p>
    {/if}
    <div class="list">
      {#each frequent as word}
        {@render wordRow(word)}
      {/each}
    </div>
    {#if passageError}<p class="notice bad" role="alert">{passageError}</p>{/if}
  </section>
{/if}
<p class="hint" bind:this={textTop}>{app.t('reading.article.contextHint')}</p>
<div class={['reading-text', !japanese && 'plain-lines']} lang={app.targetLang} aria-label={app.t('reading.article.textAria')}>
  {#each shown as segments, offset}
    {@const index = page * PAGE + offset}
    <button class="sentence" class:current={selected === index} aria-pressed={selected === index} onclick={() => select(index)}>
      {#if ruby}<Ruby {segments} />{:else}{segments.map((s) => s.Text).join('')}{/if}
      {#if showTranslation && translations[index]}<span class="zh" lang={htmlLang(app.locale)}>{translations[index]}</span>{/if}
    </button>
  {/each}
</div>
<p class="hint center">{app.t('reading.article.selectedStatus', { current: selected + 1, total: sentences.length })}</p>
<div class="reading-actions">
  <button class="btn" disabled={selected === 0} onclick={() => select(selected - 1)}>{app.t('reading.article.prevSentence')}</button>
  <button class="btn" disabled={selected >= sentences.length - 1} onclick={() => select(selected + 1)}>{app.t('reading.article.nextSentence')}</button>
  <button class="btn" aria-pressed={completed} onclick={() => { completed = !completed; save(); }}>{#if completed}<Icon name="check" />{/if}{completed ? app.t('reading.article.markedDone') : app.t('reading.article.markDone')}</button>
</div>
{#if pages > 1}
  <nav class="reading-actions" aria-label={app.t('reading.article.pagesAria')}>
    <button class="btn" disabled={page === 0} onclick={() => turnPage(page - 1)}>{app.t('reading.article.prevPage')}</button>
    <button class="btn" disabled={page >= pages - 1} onclick={() => turnPage(page + 1)}>{app.t('reading.article.nextPage')}</button>
  </nav>
  <p class="hint center">{app.t('reading.article.page', { current: page + 1, total: pages })}</p>
{/if}
{#if !saved}<p class="notice" role="status">{app.t('reading.article.progressSaveError')}</p>{/if}

{/if}
{#if round}
  <div class="reading-actions">
    <button class="btn" disabled={saving} onclick={() => { round = null; pendingGrade = null; failed = ''; turn++; }}>{app.t('shadowing.exit')}</button>
  </div>
  <p class="hint">{app.t(scheduled ? 'shadowing.schedule' : 'shadowing.note')}</p>
  {#if round.queue.length}
    <p role="status">{app.t('shadowing.progress', { n: round.queue.length })}</p>
  {:else}
    {@const retry = difficult(round)}
    <section class="card">
      <h3>{app.t('shadowing.done')}</h3>
      {#if daily?.length}
        <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('home.day.title')}</button>
      {/if}
      {#each ['good', 'hard', 'again'] as grade}
        <p>{app.t(`shadowing.${grade as Rating}`)} · {round.ratings.filter(r => r === grade).length}</p>
      {/each}
      {#each retry as i}
        <p lang={app.targetLang}>{sentences[i].map(s => s.Text).join('')}</p>
      {/each}
      {#if retry.length}
        <button class="btn primary" onclick={() => round && advance({ ...round, queue: retry })}>{app.t('shadowing.repeat', { n: retry.length })}</button>
      {/if}
    </section>
  {/if}
{:else if !staleGrade && sentences.length && typeof MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia}
  {#if remaining.length}<button class="btn primary" onclick={reviewDue}>{app.t('shadowing.due', { n: remaining.length })}</button>{/if}
  <button class="btn" onclick={() => advance(startRound(sentences.length, selected))}>{app.t('shadowing.start')}</button>
{/if}
{#if sentences[selected] && (!round || round.queue.length)}
  {#key `${turn}:${selected}`}
    <Shadowing audio={sentenceAudio[selected] ?? ''} segments={round && ruby ? sentences[selected] : undefined} rate={round && !pendingGrade ? rate : undefined} text={sentences[selected].map(s => s.Text).join('')} />
  {/key}
  {#if saving}<p role="status">{app.t('shadowing.saving')}</p>{/if}
  {#if staleGrade}
    <p class="notice bad" role="alert">{app.t('shadowing.staleGrade')}</p>
    <button class="btn" disabled={app.pending} onclick={reloadArticle}>{app.t('reading.tutor.reloadArticle')}</button>
  {:else if failed && pendingGrade}
    <p role="alert">{failed}</p>
    <button class="btn" onclick={() => pendingGrade && rate(pendingGrade.rating)}>{app.t('shadowing.retryGrade')}</button>
  {/if}
  {#if round && showTranslation && translations[selected]}<p class="hint">{translations[selected]}</p>{/if}
{/if}

{#if passage?.Words && !round}
  <section class="card passage-words">
    <h3>{app.t('reading.vocabulary.title')}</h3>
    <p class="hint">{app.t(passage.Readable ? 'reading.known.readable' : 'reading.known.share', { pct: passage.Pct })}</p>
    {#if (article.SavedPct ?? passage.Pct) < passage.Pct}<p class="hint">{app.t('reading.known.since', { pct: article.SavedPct ?? 0 })}</p>{/if}
    {#if passage.New}
      <p>{app.t('reading.vocabulary.new', { count: passage.New })}</p>
      <button class="btn block" disabled={marking} onclick={() => learnPassage(true)}>{app.t('reading.vocabulary.learnAll', { count: passage.New })}</button>
    {:else if !queued}
      <p>{app.t('reading.vocabulary.none')}</p>
    {/if}
    {#if queued}
      <p role="status">{app.t('reading.vocabulary.queued', { count: queued })}</p>
      <button class="text-link" disabled={marking} onclick={() => learnPassage(false)}>{app.t('reading.vocabulary.undo')}</button>
    {/if}
    {#if passageError}<p class="notice bad" role="alert">{passageError}</p>{/if}
  </section>
{/if}

<section class="card lookup">
  <h3>{app.t('reading.lookup.title')}</h3>
  {#if words[selected]}
    {#if words[selected].length}
      <p class="hint">{app.t(japanese ? 'reading.lookup.found' : 'reading.lookup.foundInDictionary', { n: selected + 1 })}</p>
      <div class="list">
        {#each words[selected] as word (word.Key + word.Text)}
          {#if study}<StudyWord {word} onchange={(changed) => restudy(word, changed)} />{:else}{@render wordRow(word)}{/if}
        {/each}
      </div>
    {:else}
      <p class="muted">{app.t(japanese ? 'reading.lookup.empty' : 'reading.lookup.emptyInDictionary', { n: selected + 1 })}</p>
    {/if}
  {:else}
    <p class="hint">{app.t(japanese ? 'reading.lookup.hint' : 'reading.lookup.dictionaryHint')}</p>
    <button class="btn block" disabled={lookingUp !== null} onclick={lookUp}>{lookingUp === selected ? app.t('reading.lookup.buttonBusy') : app.t('reading.lookup.button', { n: selected + 1 })}</button>
  {/if}
  {#if wordsError}<p class="notice bad" role="alert">{wordsError}</p>{/if}
</section>

<section class="card tutor">
  <h3>{app.t('reading.aiTitle')}</h3>
  {#if aiAllowed}
    <blockquote lang={app.targetLang}>{sentences[selected]?.map((s) => s.Text).join('')}</blockquote>
    <p class="hint">{app.t('reading.tutor.privacy')}</p>
    <p class="hint">{app.t('reading.tutor.scope', { n: selected + 1 })}</p>
    <div class="reading-actions">
      <button class="btn" disabled={asking || !!revisionError} onclick={() => ask(app.t('reading.tutor.promptExplain'))}>{app.t('reading.tutor.btnExplain')}</button>
      <button class="btn" disabled={asking || !!revisionError} onclick={() => ask(app.t(japanese ? 'reading.tutor.promptBreakdown' : 'reading.tutor.promptStructure'))}>{app.t(japanese ? 'reading.tutor.btnBreakdown' : 'reading.tutor.btnStructure')}</button>
    </div>
    <p class="hint">{app.t('reading.tutor.quotaNote')}</p>
    <form onsubmit={(event) => { event.preventDefault(); void ask(); }}>
      <label class="field">{app.t('reading.tutor.questionLabel')}<textarea bind:value={question} maxlength={maxQuestionLength * 2} rows="3" placeholder={app.t(japanese ? 'reading.tutor.placeholder' : 'reading.tutor.placeholderPlain')} required></textarea></label>
      <p class="hint">{app.t('reading.tutor.charCount', { count: questionLength, max: maxQuestionLength })}{questionLength > maxQuestionLength ? app.t('reading.tutor.charOverLimit') : ''}</p>
      <button class="btn primary block" disabled={asking || !!revisionError || !question.trim() || questionLength > maxQuestionLength}>{asking ? app.t('reading.tutor.submitBusy') : app.t('reading.tutor.submit')}</button>
    </form>
    {#if asking}<p class="notice" role="status">{app.t('reading.tutor.askingStatus', { n: (pendingSentence ?? 0) + 1 })}</p>{/if}
    {#if revisionError}
      <p class="notice bad" role="alert">{revisionError}</p>
      <button class="btn" disabled={app.pending} onclick={reloadArticle}>{app.t('reading.tutor.reloadArticle')}</button>
    {:else if error}
      <p class="notice bad" role="alert">{error}</p>
      <button class="btn" disabled={asking} onclick={() => ask(failedQuestion)}>{app.t('reading.tutor.retry')}</button>
    {/if}
    <div aria-live="polite" aria-busy={asking && pendingSentence === selected}>
      {#each answers[selected] ?? [] as entry}
        <article class="tutor-answer"><p class="hint">{app.t('reading.tutor.youAsked', { question: entry.question })}</p><p class="answer">{entry.answer}</p></article>
      {/each}
    </div>
    <p class="hint">{app.t('reading.tutor.historyNote')}</p>
  {:else}
    <p class="muted">{app.t(japanese ? 'reading.aiDisabled' : 'reading.aiDisabledPlain')}</p>
  {/if}
</section>

<style>
  .article-head { display: grid; gap: .5rem; margin-bottom: 1rem; }
  .article-head h2 { text-align: left; line-height: 1.7; overflow-wrap: anywhere; margin: 0; }
  .ruby-toggle { margin: 1rem 0; }
  .reading-text { margin: 1rem 0; font-size: 1.15rem; line-height: 2.6; }
  .plain-lines { line-height: 1.8; }
  .sentence { display: block; width: 100%; padding: .55rem .7rem; border: 1px solid transparent; border-radius: .4rem; background: transparent; color: var(--ink); font: inherit; text-align: left; overflow-wrap: anywhere; cursor: pointer; }
  .sentence.current { background: var(--accent-soft); border-color: var(--accent); }
  .zh { display: block; margin-top: .2rem; font-family: var(--font); font-size: .9rem; line-height: 1.6; color: var(--ink-2); }
  .reading-actions { display: flex; flex-wrap: wrap; gap: .5rem; margin: .75rem 0; }
  .reading-actions .btn { flex: 1; }
  .tutor, .lookup, .passage-words { margin-top: 1rem; }
  .frequent { margin-bottom: 1rem; }
  .lookup .list, .frequent .list { margin-top: .75rem; }
  .lookup-word { display: flex; align-items: stretch; gap: var(--space-2); }
  .lookup-word .word-row { flex: 1; min-width: 0; }
  .lookup-word .btn { flex: none; }
  blockquote { margin: .75rem 0; padding-left: .75rem; border-left: 3px solid var(--accent); overflow-wrap: anywhere; }
  textarea { width: 100%; box-sizing: border-box; font: inherit; color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: .4rem; padding: .6rem; resize: vertical; }
  .tutor-answer { border-top: 1px solid var(--line); padding-top: .75rem; margin-top: 1rem; overflow-wrap: anywhere; }
  .answer { white-space: pre-wrap; margin-top: .75rem; }
</style>
