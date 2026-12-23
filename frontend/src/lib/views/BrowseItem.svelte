<script lang="ts">
  import { app } from '../controller.svelte';
  import MnemonicCard from '../components/MnemonicCard.svelte';
  import Ruby from '../components/Ruby.svelte';
  import WordDetail from '../components/WordDetail.svelte';
  import type { BrowseItemData } from '../models';

  let { data }: { data: BrowseItemData } = $props();

  const MARKS = $derived<[string, string][]>([
    ['known', app.t('browse.item.markKnown')],
    ['weak', app.t('browse.item.markWeak')],
    // A word not practised yet has nothing to forget; it can only be asked for sooner.
    data.Practiced ? ['forgotten', app.t('browse.item.markForgotten')] : ['next', app.t('browse.item.markNext')],
    ['', app.t('browse.item.markUnmark')],
  ]);
</script>

<section class="item-head">
  <p class="item-kanji" lang="ja">{#if data.KanjiRuby?.length}<Ruby segments={data.KanjiRuby} />{:else}{data.Word.Kanji}{/if}</p>
</section>

<div class="seg marks" role="group" aria-label={app.t('browse.item.markAria')}>
  {#each MARKS as [value, label]}
    <button class="btn" class:on={value !== '' && data.Mark === value} class:danger={value === 'forgotten'} disabled={app.pending} onclick={() => app.mark(data, value === '' ? 'unmark' : value)}>{label}</button>
  {/each}
</div>

<WordDetail word={data.Word} example={data.ExampleRuby} />

{#key `${data.Word.Kanji}\t${data.Word.Kana}`}
  <MnemonicCard itemKey={`${data.Word.Kanji}\t${data.Word.Kana}`} allowed={data.MnemonicAllowed ?? false} saved={data.Mnemonic ?? null} />
{/key}

<h3 class="section-title">{app.t('browse.item.statusTitle')}</h3>
{#if !data.Practiced}
  <p class="muted">{app.t('browse.item.unpracticed')}</p>
{:else}
  <table>
    <thead><tr><th>{app.t('browse.item.colDirection')}</th><th>{app.t('browse.item.colRetention')}</th><th>{app.t('browse.item.colCorrect')}</th><th>{app.t('browse.item.colWrong')}</th><th>{app.t('browse.item.colDue')}</th></tr></thead>
    <tbody>
      {#each data.Rows ?? [] as row}
        <tr><td>{row.DirectionKey ? (app.labels.vdir?.[row.DirectionKey] ?? row.Direction) : row.Direction}</td><td>{row.Percent}%</td><td>{row.Correct}</td><td>{row.Wrong}</td><td>{row.Due}</td></tr>
      {/each}
    </tbody>
  </table>
{/if}
