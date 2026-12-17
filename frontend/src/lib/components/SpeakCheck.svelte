<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { api, userMessage } from '../api';
  import { app } from '../controller.svelte';
  import type { PronounceResult } from '../models';
  import { onBackground } from '../telegram';
  import { Recorder, canRecord } from '../recorder';

  // Reads `text` aloud and scores it; `kana` is its reading when the caller knows it.
  let { text, kana = '' }: { text: string; kana?: string } = $props();
  let phase = $state<'idle' | 'recording' | 'scoring'>('idle');
  let result = $state<PronounceResult | null>(null);
  let error = $state('');
  let recorder = $state.raw<Recorder | null>(null);
  let disposed = false;
  const promptParts = $derived.by(() => {
    const tpl = app.t('speak.recordingPrompt');
    const i = tpl.indexOf('{text}');
    return i < 0 ? [tpl, ''] : [tpl.slice(0, i), tpl.slice(i + '{text}'.length)];
  });
  onMount(() => onBackground(() => {
    if (!recorder) return;
    recorder.cancel();
    recorder = null;
    phase = 'idle';
  }));
  onDestroy(() => { disposed = true; recorder?.cancel(); });

  async function record(): Promise<void> {
    error = '';
    result = null;
    if (!canRecord()) { error = app.t('speak.unsupported'); return; }
    const take = new Recorder();
    recorder = take;
    try { await take.start(); }
    catch (err) {
      if (recorder !== take) return;
      recorder = null;
      const name = err instanceof DOMException ? err.name : '';
      error = name === 'NotAllowedError' || name === 'NotFoundError' ? app.t('speak.micPermission') : app.t('speak.micError');
      return;
    }
    if (disposed || recorder !== take) { take.cancel(); return; }
    phase = 'recording';
    const wav = await take.result;
    if (recorder !== take || !wav) return;
    recorder = null;
    if (disposed) return;
    phase = 'scoring';
    try {
      const query = new URLSearchParams({ text, kana });
      const response = await api(`/ui/api/pronounce?${query}`, new Blob([wav as BlobPart], { type: 'audio/wav' }), { 'Content-Type': 'audio/wav' });
      if (disposed) return;
      if (response.view !== 'pronounce_result') throw new Error('unexpected pronounce result');
      result = response.data;
    } catch (err) {
      if (!disposed) error = userMessage(err, app.locale);
    } finally {
      if (!disposed) phase = 'idle';
    }
  }
</script>

{#if app.config?.SpeakEnabled}
  <section class="speak" aria-live="polite">
    {#if phase === 'recording'}
      <button type="button" class="btn danger block" onclick={() => recorder?.stop()}><Icon name="stop" />{app.t('speak.recordingStop')}</button>
      <p class="hint">{promptParts[0]}<span lang="ja">{text}</span>{promptParts[1]}</p>
    {:else}
      <button type="button" class="btn block" disabled={!!recorder || phase === 'scoring'} onclick={record}><Icon name="mic" />{phase === 'scoring' ? app.t('speak.buttonScoring') : result ? app.t('speak.buttonAgain') : app.t('speak.button')}</button>
    {/if}
    {#if result}
      {#if result.Scored}
        <p class="speak-score" class:good={result.Score >= 80}><strong>{result.Score}</strong> {app.t('speak.scoreUnit')}</p>
        <p class="speak-marks" lang="ja" aria-label={app.t('speak.marksAria')}>
          {#each result.Marks ?? [] as mark}
            <span class={mark.Status} title={mark.Status === 'wrong' ? app.t('speak.wrongTitle', { heard: mark.Heard }) : mark.Status === 'missing' ? app.t('speak.missing') : mark.Status === 'extra' ? app.t('speak.extra') : ''}>{mark.Text}{#if mark.Status === 'wrong'}<small>{mark.Heard}</small>{/if}</span>
          {/each}
        </p>
        <p class="hint">{app.t('speak.legend')}</p>
      {:else}
        <p class="hint">{app.t('speak.unscorable')}</p>
      {/if}
      <p class="hint">{app.t('speak.heardLabel')} <span lang="ja">{result.Heard || app.t('speak.heardNone')}</span></p>
    {/if}
    {#if error}<p class="notice bad" role="alert">{error}</p>{/if}
    {#if !result && phase === 'idle' && !error}<p class="hint">{app.t('speak.privacyHint')}</p>{/if}
  </section>
{/if}
