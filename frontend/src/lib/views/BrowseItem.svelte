<script lang="ts">
  import { app } from '../controller.svelte';
  import Ruby from '../components/Ruby.svelte';
  import WordDetail from '../components/WordDetail.svelte';
  import type { BrowseItemData } from '../models';

  let { data }: { data: BrowseItemData } = $props();

  const MARKS: [string, string][] = [['known', '已會'], ['weak', '優先練習'], ['forgotten', '忘記了'], ['', '取消標記']];
</script>

<section class="item-head">
  <p class="item-kanji" lang="ja">{#if data.KanjiRuby?.length}<Ruby segments={data.KanjiRuby} />{:else}{data.Word.Kanji}{/if}</p>
</section>

<div class="seg marks" role="group" aria-label="標記">
  {#each MARKS as [value, label]}
    <button class="btn" class:on={value !== '' && data.Mark === value} class:danger={value === 'forgotten'} disabled={app.pending} onclick={() => app.mark(data, value === '' ? 'unmark' : value)}>{label}</button>
  {/each}
</div>

<WordDetail word={data.Word} example={data.ExampleRuby} />

<h3 class="section-title">練習狀態</h3>
{#if !data.Practiced}
  <p class="muted">尚未練習這個單字。</p>
{:else}
  <table>
    <thead><tr><th>方向</th><th>記憶率</th><th>對</th><th>錯</th><th>下次複習</th></tr></thead>
    <tbody>
      {#each data.Rows ?? [] as row}
        <tr><td>{row.Direction}</td><td>{row.Percent}%</td><td>{row.Correct}</td><td>{row.Wrong}</td><td>{row.Due}</td></tr>
      {/each}
    </tbody>
  </table>
{/if}
