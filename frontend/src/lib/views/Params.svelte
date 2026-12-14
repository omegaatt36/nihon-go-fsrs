<script lang="ts">
  import { app } from '../controller.svelte';
  import Choice from '../components/Choice.svelte';
  import type { ParamsData } from '../models';
  import { canType, optionsOf } from '../settings';

  let { data }: { data: ParamsData } = $props();

  const labels = $derived(app.labels);
  const s = app.settings;
  const typable = $derived(canType(data.Kind, data.Kind === 'vocab' ? s.vocab.direction : data.Kind === 'kana' ? s.kana.direction : undefined));
  const INPUTS: [string, string][] = [['choice', '選擇'], ['type', '輸入']];
  const save = () => app.persistSettings();
</script>

<h2>{data.Title}</h2>

{#if data.Kind === 'kana'}
  <Choice legend="文字" options={optionsOf(labels, 'mode')} bind:value={s.kana.mode} onchange={save} />
  <Choice legend="方向" options={optionsOf(labels, 'direction')} bind:value={s.kana.direction} onchange={save} />
  <Choice legend="範圍" options={optionsOf(labels, 'set')} bind:value={s.kana.set} onchange={save} />
  <Choice legend="作答方式" options={INPUTS} bind:value={s.kana.input} onchange={save} disabled={!typable} />
  {#if !typable}<p class="hint">看羅馬拼音、聽發音，在格子裡用手指或滑鼠寫出假名，再對照標準字形自己判斷寫得對不對。</p>{/if}
{:else if data.Kind === 'vocab'}
  <Choice legend="練習方向" options={optionsOf(labels, 'vdir')} bind:value={s.vocab.direction} onchange={save} stacked />
  <Choice legend="JLPT 範圍" options={optionsOf(labels, 'vset')} bind:value={s.vocab.set} onchange={save} />
  <Choice legend="作答方式" options={INPUTS} bind:value={s.vocab.input} onchange={save} disabled={!typable} />
  {#if !typable}<p class="hint">這個方向的答案是中文釋義，只能用選擇題作答。</p>{/if}
  {#if typable && s.vocab.input === 'type' && s.vocab.direction === 'meaning_to_reading'}<p class="hint">答案是漢字，輸入時需要日文輸入法。</p>{/if}
{:else if data.Kind === 'verb'}
  <Choice legend="變化形" options={optionsOf(labels, 'vbform')} bind:value={s.verb.form} onchange={save} />
  <Choice legend="JLPT 範圍" options={optionsOf(labels, 'vset')} bind:value={s.verb.set} onchange={save} />
{:else if data.Kind === 'adjective'}
  <Choice legend="變化形" options={optionsOf(labels, 'adjform')} bind:value={s.adjective.form} onchange={save} />
  <Choice legend="JLPT 範圍" options={optionsOf(labels, 'vset')} bind:value={s.adjective.set} onchange={save} />
  <p class="hint">い形容詞和な形容詞混在一起出題；答完會顯示這個字屬於哪一種。</p>
{:else if data.Kind === 'grammar'}
  <p class="hint">課本例句裡的文法被挖空，看中文選出填進去的字。題目來自每本課本上到的課次，答完會顯示這個文法的說明。需在資料目錄提供該課本的文法規則（grammar/*.json）才會啟用。</p>
{:else if data.Kind === 'order'}
  <p class="hint">看課本例句的中文，把打散的詞組依序點回去，排成原本的日文句子。題目來自每本課本上到的課次，太短或不好切的句子不會出現。</p>
{:else if data.Kind === 'sentence'}
  <p class="hint">看課本例句的中文，選出意思相同的日文句子。題目來自每本課本上到的課次，可以在課本頁面改目前上到哪一課。</p>
{:else if data.Kind === 'counter'}
  <Choice legend="範圍" options={optionsOf(labels, 'cgroup')} bind:value={s.counter.group} onchange={save} />
  <p class="hint">看寫法選出正確念法，例如 3本 是さんぼん。包含常用量詞、時間日期和百、千的變音。</p>
{:else if data.Kind === 'particle'}
  <Choice legend="JLPT 範圍" options={optionsOf(labels, 'vset')} bind:value={s.particle.set} onchange={save} />
{:else}
  <Choice legend="JLPT 範圍" options={optionsOf(labels, 'vset')} bind:value={s.cloze.set} onchange={save} />
  <Choice legend="作答方式" options={INPUTS} bind:value={s.cloze.input} onchange={save} />
{/if}

<button class="btn primary block start" disabled={app.pending} onclick={() => app.startDrill(data.Kind)}>開始練習</button>
