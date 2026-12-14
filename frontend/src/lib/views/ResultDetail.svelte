<script lang="ts">
  import { app } from '../controller.svelte';
  import { localizedAdjClass } from '../i18n';
  import AudioButton from '../components/AudioButton.svelte';
  import WordDetail from '../components/WordDetail.svelte';
  import type { Kind, Question, Result } from '../models';

  let { kind, q, result }: { kind: Kind; q: Question; result: Result } = $props();

  const word = $derived(result.Word ?? q.Word);
  const classLabel = $derived(localizedAdjClass(result.Class, result.ClassLabel, app.locale));
  const formLabel = (key: string | undefined, fallback: string) => {
    if (!key) return fallback;
    return (kind === 'adjective' ? app.labels.adjform?.[key] : app.labels.vbform?.[key]) ?? fallback;
  };
</script>

{#if kind === 'kana'}
  <section class="card kana-card">
    <p class="kana-glyph" lang="ja">{result.Glyph}</p>
    <p class="kana-romaji">{result.Romaji}</p>
    <AudioButton audio={result.Audio ?? ''} text={result.Glyph ?? ''} />
  </section>
{:else if kind === 'grammar'}
  <section class="card grammar-card">
    <p><strong>{result.Title}</strong> <AudioButton text={result.Speech ?? ''} /></p>
    {#if result.Pattern}<p class="pattern" lang="ja">{result.Pattern}</p>{/if}
    {#if result.Note}<p>{result.Note}</p>{/if}
  </section>
{:else if kind === 'order'}
  <section class="card order-card">
    <p class="chunks" lang="ja">{#each result.Chunks ?? [] as chunk, index}{#if index > 0}<span class="sep" aria-hidden="true"> / </span>{/if}<span>{chunk}</span>{/each} <AudioButton text={result.Speech ?? ''} /></p>
  </section>
{:else if kind === 'counter'}
  <section class="card counter-card">
    <p lang="ja">{q.Prompt}：{q.Answer} <AudioButton text={q.Answer} /></p>
    {#if result.Accepted && result.Accepted.length > 1}<p class="hint">{app.t('result.alsoAccepted')} <span lang="ja">{result.Accepted.slice(1).join(app.t('common.listSep'))}</span></p>{/if}
  </section>
{:else}
  {#if classLabel}<p class="class-label">{classLabel}</p>{/if}
  {#if result.Forms}
    <table class="forms">
      <tbody>
        {#each result.Forms as form}
          <tr class:tested={form.Tested}><th>{formLabel(form.Key, form.Label)}</th><td lang="ja">{form.Value}</td></tr>
        {/each}
      </tbody>
    </table>
  {/if}
  {#if word}<WordDetail {word} compact={kind === 'particle' || kind === 'cloze'} />{/if}
{/if}
