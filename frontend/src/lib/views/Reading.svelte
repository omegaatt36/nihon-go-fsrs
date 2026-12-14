<script lang="ts">
  import { app } from '../controller.svelte';
  import type { ReadingData } from '../models';
  import ReadingArticle from './ReadingArticle.svelte';

  let { data }: { data: ReadingData } = $props();
  let category = $state('all');
  const date = (value: string) => new Date(value).toLocaleDateString('zh-TW');
  const graded = $derived(data.Feed.Source.Graded);
  const articles = $derived(category === 'all' ? data.Feed.Articles : data.Feed.Articles.filter((a) => /科学|技術|テクノロジー|\b(?:IT|AI)\b|ロボット|宇宙|デジタル/i.test([a.Title, ...(a.Categories ?? [])].join(' '))));
</script>

{#if data.Feed.Warning}<p class="notice" role="status">{data.Feed.Warning} {data.Feed.Stale ? '以下保留上次取得的文章。' : ''}</p>{/if}
{#if data.Article}
  {#key `${data.Feed.Source.ID}:${data.Article.ID}:${data.Article.Revision}`}
    <ReadingArticle article={data.Article} source={data.Feed.Source} aiAllowed={data.AIAllowed} />
  {/key}
{:else}
  <h2>日文閱讀</h2>
  <p class="muted center">{graded ? '從上到的課開始，讀只用學過的字寫成的短文。' : '挑一篇有興趣的文章，慢慢讀、逐句問。'}</p>
  <nav class="source-tabs" aria-label="文章來源">
    {#each data.Sources as source}
      <button class="btn" class:primary={source.ID === data.Feed.Source.ID} aria-pressed={source.ID === data.Feed.Source.ID} disabled={app.pending} onclick={() => { category = 'all'; void app.go(`/ui/reading?source=${source.ID}`); }}>{source.Name}</button>
    {/each}
  </nav>
  <p class="hint">{data.Feed.Source.Notice}</p>
  {#if !graded}
    <label class="field">主題
      <select bind:value={category}><option value="all">全部文章</option><option value="science">科技與科學</option></select>
    </label>
  {/if}
  {#each articles as article}
    <button class="card article-link" disabled={app.pending} onclick={() => app.go(`/ui/reading?source=${data.Feed.Source.ID}&id=${article.ID}`)}>
      <span class="hint">{article.Lesson ? `第 ${article.Lesson} 課程度` : date(article.Published)} · 約 {article.Minutes} 分鐘</span>
      <strong lang="ja">{article.Title}</strong>
      <span class="hint">{(article.Categories ?? []).slice(0, 3).join(' · ')}</span>
    </button>
  {:else}
    <p class="muted center empty">{category === 'science' ? '目前的來源清單沒有符合的科技文章，試試全部文章或另一個來源。' : '目前沒有可讀文章，請稍後再試，或切換另一個來源。'}</p>
  {/each}
  {#if !graded}
    <button class="btn block" disabled={app.pending} onclick={() => app.go(`/ui/reading?source=${data.Feed.Source.ID}`)}>重新載入</button>
  {/if}
  {#if !data.Feed.FetchedAt.startsWith('0001-')}
    <p class="hint center">清單取得時間：{new Date(data.Feed.FetchedAt).toLocaleString('zh-TW')}。每 30 分鐘最多更新一次；文章日期以原站為準。</p>
  {/if}
{/if}

<style>
  .source-tabs { display: flex; flex-wrap: wrap; gap: .5rem; margin: 1rem 0; }
  .source-tabs .btn { flex: 1; }
  .article-link { display: grid; gap: .5rem; width: 100%; text-align: left; color: var(--ink); cursor: pointer; }
  .article-link strong { font-size: 1.1rem; line-height: 1.8; overflow-wrap: anywhere; }
  .empty { padding: 1.5rem 0; }
</style>
