<script lang="ts">
  import { app } from '../controller.svelte';
  import Choice from '../components/Choice.svelte';
  import type { ParamsData } from '../models';
  import { canType, optionsOf, wordDrillSettings, type WordDrillSettings } from '../settings';

  let { data }: { data: ParamsData } = $props();

  const labels = $derived(app.labels);
  const s = app.settings;
  const typable = $derived(canType(data.Kind, data.Kind === 'vocab' ? s.vocab.direction : data.Kind === 'kana' ? s.kana.direction : undefined));
  const INPUTS = $derived<[string, string][]>([['choice', app.t('labels.input.choice')], ['type', app.t('labels.input.type')]]);
  const SENTENCE_DIRECTIONS = $derived<[string, string][]>([['mixed', app.t('params.sentence.mixed')], ['zh_ja', app.t('params.sentence.compose')]]);
  const appDrill = $derived(app.appDrill(data.Kind));
  const wordDrill = $derived(wordDrillSettings(s, data.Kind));
  const listens = $derived(data.Kind === 'lesson_word' || !!appDrill?.ListenHint);
  const spells = $derived(data.Kind === 'lesson_word' || !!appDrill?.Typed);
  const LISTENING = $derived<[string, string][]>([['mixed', app.t('params.listening.on')], [data.Kind === 'lesson_word' ? 'meaning_to_word' : 'pick', app.t('params.listening.off')]]);
  function setWordDrill(change: Partial<WordDrillSettings>): void {
    const next = { ...wordDrill, ...change };
    if (data.Kind === 'lesson_word') s.lesson_word = next;
    else s.app_drills[data.Kind] = next;
    save();
  }
  const save = () => app.persistSettings();
</script>

<h2>{app.kindTitle(data.Kind)}</h2>

{#if data.Kind === 'kana'}
  <Choice legend={app.t('params.kana.mode')} options={optionsOf(labels, 'mode')} bind:value={s.kana.mode} onchange={save} />
  <Choice legend={app.t('params.kana.direction')} options={optionsOf(labels, 'direction')} bind:value={s.kana.direction} onchange={save} />
  <Choice legend={app.t('params.common.scope')} options={optionsOf(labels, 'set')} bind:value={s.kana.set} onchange={save} />
  <Choice legend={app.t('params.common.input')} options={INPUTS} bind:value={s.kana.input} onchange={save} disabled={!typable} />
  {#if !typable}<p class="hint">{app.t('params.kana.writingHint')}</p>{/if}
{:else if data.Kind === 'vocab'}
  <Choice legend={app.t('params.vocab.direction')} options={optionsOf(labels, 'vdir')} bind:value={s.vocab.direction} onchange={save} stacked />
  <Choice legend={app.t('params.common.jlptSet')} options={optionsOf(labels, 'vset')} bind:value={s.vocab.set} onchange={save} />
  <Choice legend={app.t('params.common.input')} options={INPUTS} bind:value={s.vocab.input} onchange={save} disabled={!typable} />
  {#if !typable}<p class="hint">{app.t('params.vocab.meaningChoiceOnlyHint')}</p>{/if}
  {#if s.vocab.direction === 'kanji_to_reading'}<p class="hint">{app.t('params.vocab.kanjiReadingHint')}</p>{/if}
  {#if s.vocab.direction === 'by_shape'}<p class="hint">{app.t('params.vocab.byShapeHint')}</p>{/if}
  {#if s.vocab.direction === 'listening_to_word'}<p class="hint">{app.t('params.vocab.listeningWordHint')}</p>{/if}
  {#if typable && s.vocab.input === 'type' && s.vocab.direction === 'meaning_to_reading'}<p class="hint">{app.t('params.vocab.kanjiInputHint')}</p>{/if}
{:else if data.Kind === 'verb'}
  <Choice legend={app.t('params.common.form')} options={optionsOf(labels, 'vbform')} bind:value={s.verb.form} onchange={save} />
  <Choice legend={app.t('params.common.jlptSet')} options={optionsOf(labels, 'vset')} bind:value={s.verb.set} onchange={save} />
{:else if data.Kind === 'adjective'}
  <Choice legend={app.t('params.common.form')} options={optionsOf(labels, 'adjform')} bind:value={s.adjective.form} onchange={save} />
  <Choice legend={app.t('params.common.jlptSet')} options={optionsOf(labels, 'vset')} bind:value={s.adjective.set} onchange={save} />
  <p class="hint">{app.t('params.adjective.hint')}</p>
{:else if data.Kind === 'grammar'}
  <p class="hint">{app.t(app.targetLang === 'ja' ? 'params.grammar.hint' : 'params.grammar.courseHint')}</p>
{:else if data.Kind === 'lesson_cloze'}
  <p class="hint">{app.t('params.lessonCloze.hint')}</p>
{:else if data.Kind === 'order'}
  <p class="hint">{app.t('params.order.hint')}</p>
{:else if data.Kind === 'sentence'}
  <Choice legend={app.t('params.sentence.direction')} options={SENTENCE_DIRECTIONS} bind:value={s.sentence.direction} onchange={save} stacked />
  <p class="hint">{app.t('params.sentence.hint')}</p>
  {#if s.sentence.direction === 'mixed'}<p class="hint">{app.t('params.sentence.listeningHint')}</p>{/if}
{:else if data.Kind === 'counter'}
  <Choice legend={app.t('params.common.scope')} options={optionsOf(labels, 'cgroup')} bind:value={s.counter.group} onchange={save} />
  <p class="hint">{app.t('params.counter.hint')}</p>
{:else if data.Kind === 'kanji'}
  <Choice legend={app.t('params.kanji.direction')} options={optionsOf(labels, 'kdir')} bind:value={s.kanji.direction} onchange={save} stacked />
  <Choice legend={app.t('params.common.jlptSet')} options={optionsOf(labels, 'vset')} bind:value={s.kanji.set} onchange={save} />
  <p class="hint">{app.t('params.kanji.hint')}</p>
{:else if data.Kind === 'onyomi'}
  <p class="hint">{app.t('params.onyomi.hint')}</p>
  <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/onyomi')}>{app.t('onyomi.title')}</button>
{:else if data.Kind === 'particle'}
  <Choice legend={app.t('params.common.jlptSet')} options={optionsOf(labels, 'vset')} bind:value={s.particle.set} onchange={save} />
{:else if data.Kind === 'cloze'}
  <Choice legend={app.t('params.cloze.set')} options={optionsOf(labels, 'vset')} bind:value={s.cloze.set} onchange={save} />
  <Choice legend={app.t('params.common.input')} options={INPUTS} bind:value={s.cloze.input} onchange={save} />
{:else}
  <p class="hint">{data.Kind === 'lesson_word' ? app.t('params.lessonWord.hint') : app.appDrillHint(data.Kind)}</p>
  {#if listens}
    <Choice legend={app.t('params.listening.legend')} options={LISTENING} bind:value={() => wordDrill.direction, (direction) => setWordDrill({ direction })} />
    {#if wordDrill.direction === 'mixed'}<p class="hint">{app.t('params.listening.hint')}</p>{/if}
  {/if}
  {#if spells}
    <Choice legend={app.t('params.common.input')} options={INPUTS} bind:value={() => wordDrill.input, (input) => setWordDrill({ input: input as WordDrillSettings['input'] })} />
  {/if}
{/if}

<button class="btn primary block start" disabled={app.pending} onclick={() => app.startDrill(data.Kind)}>{app.t('params.start')}</button>
