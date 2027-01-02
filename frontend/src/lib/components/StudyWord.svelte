<script lang="ts">
  import { api, userMessage } from '../api';
  import { app } from '../controller.svelte';
  import { parseGloss } from '../gloss';
  import type { ReadingWord } from '../models';
  import AudioButton from './AudioButton.svelte';
  import Gloss from './Gloss.svelte';
  import Icon from './Icon.svelte';

  let { word, onchange }: { word: ReadingWord; onchange: (word: ReadingWord) => void } = $props();
  const uid = $props.id();
  const MAX_MEANING = 60;
  const textbook = $derived(!!word.Key && !word.Own);
  let editing = $state(false);
  let busy = $state(false);
  let error = $state('');
  let meaning = $state('');

  function open() {
    meaning = parseGloss(word.Summary)[0]?.text ?? '';
    error = '';
    editing = !editing;
  }

  async function send(path: string, fields: Record<string, string>) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      const response = await api(path, new URLSearchParams(fields));
      if (response.view !== 'reading_words') throw new Error('unexpected word to study');
      const saved = response.data.Words?.[0];
      onchange(saved ? { ...saved, Surface: word.Surface } : { ...word, Key: '', Own: false, State: 'new' });
      editing = false;
    } catch (err) { error = userMessage(err, app.locale); }
    finally { busy = false; }
  }
  const add = (text: string) => send('/ui/reading/study', { word: word.Key || word.Text, meaning: text });
  const remove = () => send('/ui/reading/study/remove', { word: word.Key });
</script>

<div class="study-word">
  <div class="word-row">
    <span class="word-main">
      <strong lang={app.targetLang}>{word.Text}</strong>
      {#if word.Reading}<small lang={app.targetLang} class="muted">{word.Reading}</small>{/if}
      {#if word.Surface && word.Surface.toLowerCase() !== word.Text.toLowerCase()}<small lang={app.targetLang} class="muted">{app.t('reading.lookup.inText', { surface: word.Surface })}</small>{/if}
    </span>
    <span class="word-sum">{#if word.Summary}<Gloss text={word.Summary} inline />{:else}<span class="muted">{app.t('reading.lookup.noMeaning')}</span>{/if}</span>
    <span class="word-meta">
      <AudioButton text={word.Text} />
      {#if word.State === 'met'}<small class="muted">{app.t('reading.lookup.met')}</small>{:else if word.Own}<small class="muted">{app.t('reading.study.added')}</small>{/if}
      {#if textbook}
        {#if word.State !== 'met'}
          <button type="button" class={['btn', word.State === 'next' && 'on']} aria-pressed={word.State === 'next'} aria-label={app.t('reading.lookup.learnNextAria', { word: word.Text })} disabled={busy} onclick={() => (word.State === 'next' ? remove() : add(''))}>{#if word.State === 'next'}<Icon name="check" />{/if}{app.t(word.State === 'next' ? 'reading.lookup.queued' : 'reading.lookup.learnNext')}</button>
        {/if}
      {:else}
        <button type="button" class="btn" aria-expanded={editing} aria-controls={`${uid}-form`} aria-label={app.t(word.Own ? 'reading.study.editAria' : 'reading.study.addAria', { word: word.Text })} disabled={busy} onclick={open}>{app.t(word.Own ? 'reading.study.edit' : 'reading.study.add')}</button>
      {/if}
    </span>
  </div>
  {#if editing}
    <form id={`${uid}-form`} onsubmit={(event) => { event.preventDefault(); void add(meaning); }}>
      <label class="field">{app.t('reading.study.meaning', { word: word.Text })}<input maxlength={MAX_MEANING} autocomplete="off" bind:value={meaning} required /></label>
      <div class="study-actions">
        <button class="btn primary" disabled={busy || !meaning.trim()}>{app.t(word.Own ? 'reading.study.save' : 'reading.study.confirm')}</button>
        {#if word.Own}<button type="button" class="btn danger" disabled={busy} onclick={remove}>{app.t('reading.study.remove')}</button>{/if}
      </div>
    </form>
  {/if}
  {#if error}<p class="notice bad" role="alert">{error}</p>{/if}
</div>

<style>
  .study-word { border: 1px solid var(--line); border-radius: var(--radius-control); background: var(--surface); }
  .word-row { border: 0; background: transparent; cursor: default; }
  .word-main { flex-wrap: wrap; }
  .word-meta { flex-wrap: wrap; }
  .word-meta .btn { margin-left: auto; }
  form { padding: 0 var(--space-4) var(--space-3); }
  .study-actions { display: flex; gap: var(--space-2); margin-top: var(--space-2); }
  .study-actions .btn { flex: 1; }
</style>
