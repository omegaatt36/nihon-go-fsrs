<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import { app } from '../controller.svelte';
  import Gloss from '../components/Gloss.svelte';
  import type { BrowseData } from '../models';

  let { data }: { data: BrowseData } = $props();

  const LEVELS = ['n5', 'n4', 'n3', 'n2', 'n1'];
  const MARKS = $derived<Record<string, string>>({
    known: app.t('browse.markKnown'),
    weak: app.t('browse.markWeak'),
    next: app.t('browse.markNext'),
  });
</script>

<h2>{app.t('browse.title')}</h2>

<form class="card filters" onsubmit={(event) => app.submitForm(event, '/ui/browse', 'GET')}>
  <label class="field">{app.t('browse.query')}<input type="search" name="q" value={data.Query} placeholder={app.t('browse.queryPlaceholder')} /></label>
  <div class="grid-2">
    <label class="field">{app.t('browse.level')}
      <select name="set" value={data.Set || 'all'}>
        <option value="all">{app.t('browse.allLevels')}</option>
        {#each LEVELS as level}<option value={level}>{level.toUpperCase()}</option>{/each}
      </select>
    </label>
    <label class="field">{app.t('browse.retention')}
      <select name="band" value={data.Band}>
        <option value="">{app.t('browse.allBands')}</option>
        {#each data.Bands as band}<option value={band.Value}>{band.Label}</option>{/each}
      </select>
    </label>
  </div>
  <button class="btn primary block" disabled={app.pending}>{app.t('browse.submit')}</button>
</form>

<p class="hint">{app.t('browse.summary', { total: data.Total, page: data.Page, totalPages: data.TotalPages })}</p>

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
          <span class="bar thin" aria-label={app.t('browse.retentionAria', { percent: row.Percent })}><span style:width="{row.Percent}%"></span></span>
          <small class="muted">{row.Percent}%</small>
        {:else}<small class="muted">{app.t('browse.unpracticed')}</small>{/if}
        {#if MARKS[row.Mark]}<span class="chip accent">{MARKS[row.Mark]}</span>{/if}
      </span>
    </button>
  {:else}
    <p class="muted center">{app.t('browse.empty')}</p>
  {/each}
</div>

<nav class="pager">
  <button class="btn" disabled={!data.PrevHref || app.pending} onclick={() => app.go(data.PrevHref)}><Icon name="prev" />{app.t('browse.prev')}</button>
  <button class="btn" disabled={!data.NextHref || app.pending} onclick={() => app.go(data.NextHref)}>{app.t('browse.next')}<Icon name="next" /></button>
</nav>
