<script lang="ts">
  import { app } from '../controller.svelte';
  import { kanaSpeech } from '../audio';
  import { localizedAdjClass, localizedKanjiMeaning, localizedWordGloss } from '../i18n';
  import AudioButton from '../components/AudioButton.svelte';
  import Gloss from '../components/Gloss.svelte';
  import OnyomiTally from '../components/OnyomiTally.svelte';
  import WordDetail from '../components/WordDetail.svelte';
  import type { Kind, Question, Result } from '../models';

  let { kind, q, result }: { kind: Kind; q: Question; result: Result } = $props();

  const word = $derived(result.Word ?? q.Word);
  const kanji = $derived(result.Kanji ?? q.Kanji);
  const kanjiMeaning = $derived(localizedKanjiMeaning(kanji, app.locale));
  const mandarinRule = { ng: 'result.kanji.mandarinNg', n: 'result.kanji.mandarinN', entering: 'result.kanji.mandarinEntering' } as const;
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
    <AudioButton audio={result.Audio ?? ''} text={kanaSpeech(result.Glyph ?? '')} />
  </section>
{:else if kind === 'grammar'}
  <section class="card grammar-card">
    <p><strong>{result.Title}</strong> <AudioButton audio={result.Audio ?? ''} text={result.Speech ?? ''} /></p>
    {#if result.Pattern}<p class="pattern" lang={app.targetLang}>{result.Pattern}</p>{/if}
    {#if result.Note}<p>{result.Note}</p>{/if}
  </section>
{:else if kind === 'lesson_cloze'}
  <section class="card">
    <p><strong lang={app.targetLang}>{result.Title}</strong> <AudioButton text={result.Title ?? ''} /></p>
    {#if result.Reading}<p class="hint reading" lang={app.targetLang}>{result.Reading}</p>{/if}
    <p>{result.Meaning}</p>
  </section>
{:else if kind === 'order'}
  <section class="card order-card">
    <p class="chunks" lang={app.targetLang}>{#each result.Chunks ?? [] as chunk, index}{#if index > 0}<span class="sep" aria-hidden="true">{[q.Joiner, '/', q.Joiner].join('')}</span>{/if}<span>{chunk}</span>{/each} <AudioButton audio={result.Audio ?? ''} text={result.Speech ?? ''} /></p>
  </section>
{:else if kind === 'counter'}
  <section class="card counter-card">
    <p lang="ja">{q.Prompt}：{q.Answer} <AudioButton audio={result.Audio ?? ''} text={q.Answer} /></p>
    {#if result.Accepted && result.Accepted.length > 1}<p class="hint">{app.t('result.alsoAccepted')} <span lang="ja">{result.Accepted.slice(1).join(app.t('common.listSep'))}</span></p>{/if}
  </section>
{:else if result.Onyomi}
  {@const o = result.Onyomi}
  <section class="card onyomi-card">
    <p class="label">{app.t(o.Untaught ? 'result.onyomi.newRule' : 'result.onyomi.rule')}</p>
    <p class="onyomi-rule"><strong>{o.Rule.From} → {o.Rule.To}</strong></p>
    {#if o.Exception}<p>{app.t(o.FitsRule && !result.Correct ? 'result.onyomi.exceptionFits' : 'result.onyomi.exception')}</p>{/if}
    {#if o.Untaught || !result.Correct}
      <p>{o.Rule.Text}</p>
      <p class="hint">{app.t('onyomi.holds', { holds: o.Rule.Holds, total: o.Rule.Total })}</p>
    {/if}
    <p><span lang="ja">{o.Word}（{o.WordReading}）</span> <AudioButton text={o.WordReading} /></p>
    {#if o.Others?.length}<p class="hint">{app.t('result.onyomi.others')} <span lang="ja">{o.Others.join('・')}</span></p>{/if}
    {#if o.Tally}<OnyomiTally tally={o.Tally} />{/if}
  </section>
{:else if kind === 'kanji' && kanji}
  <section class="card kanji-card">
    <div class="kanji-head">
      <p class="kanji-glyph" lang="ja">{kanji.Char}</p>
      <AudioButton text={result.Speech || kanji.Speech} />
    </div>
    {#if kanjiMeaning}<p class="kanji-meaning">{kanjiMeaning}</p>{/if}
    <dl class="kanji-facts">
      {#if kanji.On?.length}<dt>{app.t('result.kanji.on')}</dt><dd lang="ja">{kanji.On.join('・')}</dd>{/if}
      {#if kanji.Kun?.length}<dt>{app.t('result.kanji.kun')}</dt><dd lang="ja">{kanji.Kun.join('・')}</dd>{/if}
      {#if kanji.Strokes}<dt>{app.t('result.kanji.strokes')}</dt><dd>{kanji.Strokes}</dd>{/if}
      {#if result.Mandarin?.Pinyin}<dt>{app.t('result.kanji.mandarin')}</dt><dd lang="zh-Latn-pinyin">{result.Mandarin.Pinyin}</dd>{/if}
    </dl>
    {#each result.Mandarin?.Hints ?? [] as hint}
      <p class="hint mandarin-hint">{app.t(mandarinRule[hint.Rule], { on: hint.On.join('・') })}</p>
    {/each}
    {#if result.Examples?.length}
      <p class="label">{app.t('result.kanji.examples')}</p>
      <ul class="kanji-examples">
        {#each result.Examples as example}
          <li><span lang="ja">{example.Kanji}（{example.Kana}）</span> <AudioButton audio={example.Audio} text={example.Kana} /> <Gloss text={localizedWordGloss(example, app.locale)} inline /></li>
        {/each}
      </ul>
    {/if}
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
