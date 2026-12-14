<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import { APIError, api, userMessage } from '../api';
  import { app } from '../controller.svelte';
  import Gloss from '../components/Gloss.svelte';
  import Ruby from '../components/Ruby.svelte';
  import type { ReadingArticle, ReadingSource, ReadingWord } from '../models';
  import { loadReadingProgress, saveReadingProgress } from '../reading-progress';

  let { article, source, aiAllowed }: { article: ReadingArticle; source: ReadingSource; aiAllowed: boolean } = $props();
  const sentences = $derived(article.Sentences ?? []);
  let selected = $state(0);
  let ruby = $state(true);
  let showZH = $state(false);
  const translations = $derived(article.Translations ?? []);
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
  let lookingUp = $state<number | null>(null);
  let wordsError = $state('');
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
      if (!disposed && selected === index) wordsError = userMessage(err);
    }
    finally { if (!disposed) lookingUp = null; }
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
      if (err instanceof APIError && err.status === 409) revisionError = userMessage(err);
      else if (selected === index) { error = userMessage(err); failedQuestion = submitted; }
    }
    finally { if (!disposed) { asking = false; pendingSentence = null; } }
  }

  async function reloadArticle(): Promise<void> {
    const query = new URLSearchParams({ source: source.ID, id: article.ID });
    if (await app.go(`/ui/reading?${query}`) && !disposed) revisionError = '';
  }
</script>

<header class="article-head">
  <p class="hint">{source.Name} · {article.Lesson ? `第 ${article.Lesson} 課程度` : new Date(article.Published).toLocaleDateString('zh-TW')} · 約 {article.Minutes} 分鐘</p>
  <h2 lang="ja">{article.Title}</h2>
  {#if article.Authors.length}<p class="hint">作者／譯者：{article.Authors.join('、')}</p>{/if}
  <p class="hint">{#if article.URL}<a href={article.URL} target="_blank" rel="noopener noreferrer">閱讀原站文章 ↗</a> · {/if}{#if source.ID === 'globalvoices'}<a href="https://creativecommons.org/licenses/by/3.0/" target="_blank" rel="noopener noreferrer">{source.License}</a>{:else}{source.License}{/if}</p>
</header>
<p class="hint">{source.Notice}</p>
<label class="toggle ruby-toggle"><span>顯示ふりがな</span><input type="checkbox" bind:checked={ruby} onchange={save} /></label>
{#if translations.length}<label class="toggle ruby-toggle"><span>顯示中文翻譯</span><input type="checkbox" bind:checked={showZH} /></label>{/if}
<p class="hint">點選一句，可記住閱讀位置、查這句的單字或向 AI 提問。進度僅儲存在這個裝置。</p>
<div class="reading-text" lang="ja" aria-label="文章內容">
  {#each sentences as segments, index}
    <button class="sentence" class:current={selected === index} aria-pressed={selected === index} onclick={() => select(index)}>
      {#if ruby}<Ruby {segments} />{:else}{segments.map((s) => s.Text).join('')}{/if}
      {#if showZH && translations[index]}<span class="zh" lang="zh-Hant">{translations[index]}</span>{/if}
    </button>
  {/each}
</div>
<p class="hint center">目前選擇第 {selected + 1} / {sentences.length} 句</p>
<div class="reading-actions">
  <button class="btn" disabled={selected === 0} onclick={() => select(selected - 1)}>上一句</button>
  <button class="btn" disabled={selected >= sentences.length - 1} onclick={() => select(selected + 1)}>下一句</button>
  <button class="btn" aria-pressed={completed} onclick={() => { completed = !completed; save(); }}>{completed ? '已讀完 ✓' : '標記讀完'}</button>
</div>
{#if !saved}<p class="notice" role="status">無法儲存閱讀位置，離開後可能需要重新選句。</p>{/if}

<section class="card lookup">
  <h3>這句的單字</h3>
  {#if words[selected]}
    {#if words[selected].length}
      <p class="hint">第 {selected + 1} 句中收錄在 JLPT 單字表的字，點選可看讀音、例句與標記。</p>
      <div class="list">
        {#each words[selected] as word}
          <button class="word-row" disabled={app.pending} onclick={() => app.go(word.DetailHref)}>
            <span class="word-main">
              <strong lang="ja">{word.Kanji || word.Kana}</strong>
              {#if word.Kana !== word.Kanji}<small lang="ja" class="muted">{word.Kana}</small>{/if}
              {#if word.Surface !== word.Kanji && word.Surface !== word.Kana}<small lang="ja" class="muted">（文中：{word.Surface}）</small>{/if}
            </span>
            <span class="word-sum"><Gloss text={word.Summary} inline /></span>
            <span class="word-meta"><span class="chip">{word.Level}</span></span>
          </button>
        {/each}
      </div>
    {:else}
      <p class="muted">第 {selected + 1} 句沒有收錄在 JLPT 單字表的字。</p>
    {/if}
  {:else}
    <p class="hint">用內建字典斷詞，再對照 N5–N1 單字表；不會送出到外部服務。斷詞可能誤判專有名詞。</p>
    <button class="btn block" disabled={lookingUp !== null} onclick={lookUp}>{lookingUp === selected ? '查詢中…' : `查第 ${selected + 1} 句的單字`}</button>
  {/if}
  {#if wordsError}<p class="notice bad" role="alert">{wordsError}</p>{/if}
</section>

<section class="card tutor">
  <h3>AI 陪讀</h3>
  {#if aiAllowed}
    <blockquote lang="ja">{sentences[selected]?.map((s) => s.Text).join('')}</blockquote>
    <p class="hint">只在提問時，將選句、前後文與問題送交 Gemini。AI 的解釋可能有誤。</p>
    <p class="hint">針對第 {selected + 1} 句提問</p>
    <div class="reading-actions">
      <button class="btn" disabled={asking || !!revisionError} onclick={() => ask('請解釋這句的意思與重要文法。')}>解釋這一句</button>
      <button class="btn" disabled={asking || !!revisionError} onclick={() => ask('請幫我斷句，並解釋助詞的用法。')}>斷句與助詞</button>
    </div>
    <p class="hint">每小時最多 20 次提問；每次獨立回答，不會帶入先前問答。</p>
    <form onsubmit={(event) => { event.preventDefault(); void ask(); }}>
      <label class="field">你的問題<textarea bind:value={question} maxlength={maxQuestionLength * 2} rows="3" placeholder="例如：這裡的「として」是什麼意思？" required></textarea></label>
      <p class="hint">{questionLength} / {maxQuestionLength} 字{questionLength > maxQuestionLength ? '，請縮短問題。' : ''}</p>
      <button class="btn primary block" disabled={asking || !!revisionError || !question.trim() || questionLength > maxQuestionLength}>{asking ? 'AI 正在思考…' : '送出問題'}</button>
    </form>
    {#if asking}<p class="notice" role="status">正在解釋第 {(pendingSentence ?? 0) + 1} 句，你可以繼續閱讀，回答會留在原句下方。</p>{/if}
    {#if revisionError}
      <p class="notice bad" role="alert">{revisionError}</p>
      <button class="btn" disabled={app.pending} onclick={reloadArticle}>重新載入文章</button>
    {:else if error}
      <p class="notice bad" role="alert">{error}</p>
      <button class="btn" disabled={asking} onclick={() => ask(failedQuestion)}>重試這個問題</button>
    {/if}
    <div aria-live="polite" aria-busy={asking && pendingSentence === selected}>
      {#each answers[selected] ?? [] as entry}
        <article class="tutor-answer"><p class="hint">你問：{entry.question}</p><p class="answer">{entry.answer}</p></article>
      {/each}
    </div>
    <p class="hint">問答紀錄僅留在此頁，離開後會清除。</p>
  {:else}
    <p class="muted">AI 陪讀尚未開放給此帳號，你仍可選句、查看讀音與儲存閱讀進度。</p>
  {/if}
</section>

<style>
  .article-head { display: grid; gap: .5rem; margin-bottom: 1rem; }
  .article-head h2 { text-align: left; line-height: 1.7; overflow-wrap: anywhere; margin: 0; }
  .ruby-toggle { margin: 1rem 0; }
  .reading-text { margin: 1rem 0; font-size: 1.15rem; line-height: 2.6; }
  .sentence { display: block; width: 100%; padding: .55rem .7rem; border: 1px solid transparent; border-radius: .4rem; background: transparent; color: var(--ink); font: inherit; text-align: left; overflow-wrap: anywhere; cursor: pointer; }
  .sentence.current { background: var(--accent-soft); border-color: var(--accent); }
  .zh { display: block; margin-top: .2rem; font-family: var(--font); font-size: .9rem; line-height: 1.6; color: var(--ink-2); }
  .reading-actions { display: flex; flex-wrap: wrap; gap: .5rem; margin: .75rem 0; }
  .reading-actions .btn { flex: 1; }
  .tutor, .lookup { margin-top: 1rem; }
  .lookup .list { margin-top: .75rem; }
  blockquote { margin: .75rem 0; padding-left: .75rem; border-left: 3px solid var(--accent); overflow-wrap: anywhere; }
  textarea { width: 100%; box-sizing: border-box; font: inherit; color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: .4rem; padding: .6rem; resize: vertical; }
  .tutor-answer { border-top: 1px solid var(--line); padding-top: .75rem; margin-top: 1rem; overflow-wrap: anywhere; }
  .answer { white-space: pre-wrap; margin-top: .75rem; }
</style>
