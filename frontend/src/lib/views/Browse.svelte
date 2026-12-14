<script lang="ts">
  import { app } from '../controller.svelte';
  import Gloss from '../components/Gloss.svelte';
  import type { BrowseData } from '../models';

  let { data }: { data: BrowseData } = $props();

  const LEVELS = ['n5', 'n4', 'n3', 'n2', 'n1'];
  const MARKS: Record<string, string> = { known: '已會', weak: '優先練習' };
</script>

<h2>詞庫</h2>

<form class="card filters" onsubmit={(event) => app.submitForm(event, '/ui/browse', 'GET')}>
  <label class="field">搜尋<input type="search" name="q" value={data.Query} placeholder="漢字、讀音或意思" /></label>
  <div class="grid-2">
    <label class="field">級別
      <select name="set" value={data.Set || 'all'}>
        <option value="all">全級</option>
        {#each LEVELS as level}<option value={level}>{level.toUpperCase()}</option>{/each}
      </select>
    </label>
    <label class="field">記憶率
      <select name="band" value={data.Band}>
        <option value="">全部</option>
        {#each data.Bands as band}<option value={band.Value}>{band.Label}</option>{/each}
      </select>
    </label>
  </div>
  <button class="btn primary block" disabled={app.pending}>搜尋</button>
</form>

<p class="hint">共 {data.Total} 字 · 第 {data.Page} / {data.TotalPages} 頁</p>

<div class="list">
  {#each data.Rows ?? [] as row}
    <button class="word-row" onclick={() => app.go(row.DetailHref)}>
      <span class="word-main">
        <strong lang="ja">{row.Kanji}</strong>
        {#if row.Kana !== row.Kanji}<small lang="ja" class="muted">{row.Kana}</small>{/if}
      </span>
      <span class="word-sum"><Gloss text={row.Summary} inline /></span>
      <span class="word-meta">
        <span class="chip">{row.Level}</span>
        {#if row.Practiced}
          <span class="bar thin" aria-label="記憶率 {row.Percent}%"><span style:width="{row.Percent}%"></span></span>
          <small class="muted">{row.Percent}%</small>
        {:else}<small class="muted">尚未練習</small>{/if}
        {#if MARKS[row.Mark]}<span class="chip accent">{MARKS[row.Mark]}</span>{/if}
      </span>
    </button>
  {:else}
    <p class="muted center">沒有符合條件的單字。</p>
  {/each}
</div>

<nav class="pager">
  <button class="btn" disabled={!data.PrevHref || app.pending} onclick={() => app.go(data.PrevHref)}>← 上一頁</button>
  <button class="btn" disabled={!data.NextHref || app.pending} onclick={() => app.go(data.NextHref)}>下一頁 →</button>
</nav>
