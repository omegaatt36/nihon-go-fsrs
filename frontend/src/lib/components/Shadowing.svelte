<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import Icon from './Icon.svelte';
  import { app } from '../controller.svelte';
  import { SLOW_RATE } from '../audio';
  import { onBackground } from '../telegram';
  import { Take } from '../shadowing';

  import Ruby from './Ruby.svelte';
  import type { Segment } from '../models';
  import type { Rating } from '../shadow-round';

  // settled turns true once recording is no longer this line's next step:
  // the learner has a take, or this browser cannot record. A parent moves its
  // main button on from recording then.
  let { audio = '', text, rate, segments, settled = $bindable(false) }: { audio?: string; text: string; segments?: Segment[]; rate?: (rating: Rating) => void; settled?: boolean } = $props();
  const supported = typeof MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia;
  let phase = $state<'idle' | 'asking' | 'recording' | 'saving'>('idle');
  if (!supported) settled = true;
  let take: Take | undefined;
  let timer: ReturnType<typeof setInterval>;
  let seconds = $state(0);
  let url = $state('');
  let replay = $state<HTMLAudioElement>();
  let error = $state('');
  let speechFallback = $state(false);
  $effect(() => {
    void audio;
    void text;
    speechFallback = false;
  });
  const activeAudio = $derived(speechFallback ? '' : (audio ?? ''));
  const sample = $derived(app.audioState.audio === activeAudio && app.audioState.text === text ? app.audioState.status : 'idle');

  function listen(rate: number) {
    replay?.pause();
    app.play(activeAudio, text, rate);
  }

  function stop() {
    clearInterval(timer);
    phase = 'saving';
    take?.stop();
  }

  async function record() {
    replay?.pause();
    app.stopAudio();
    error = '';
    phase = 'asking';
    const current = take = new Take();
    await current.start(clip => {
      clearInterval(timer);
      if (url) URL.revokeObjectURL(url);
      url = URL.createObjectURL(clip);
      settled = true;
      phase = 'idle';
    }, () => {
      clearInterval(timer);
      phase = 'idle';
      error = app.t('shadowing.failed');
    });
    if (current !== take || phase !== 'asking') return;
    phase = 'recording';
    seconds = 0;
    timer = setInterval(() => {
      if (++seconds >= 30) stop();
    }, 1000);
  }

  onMount(() => onBackground(() => {
    replay?.pause();
    if (phase === 'recording') stop();
    if (phase === 'asking') {
      take?.dispose();
      take = undefined;
      phase = 'idle';
    }
  }));

  onDestroy(() => {
    phase = 'idle';
    clearInterval(timer);
    take?.dispose();
    replay?.pause();
    if (url) URL.revokeObjectURL(url);
    if (app.audioState.audio === activeAudio && app.audioState.text === text) app.stopAudio();
  });
</script>

<section class="card shadow">
  <h3>{app.t('shadowing.title')}</h3>
  <p lang={app.targetLang}>{#if segments}<Ruby {segments} />{:else}{text}{/if}</p>
  <div class="controls">
    <button class="btn" disabled={phase !== 'idle'} onclick={() => listen(1)}><Icon name="play" />{app.t('shadowing.listen')}</button>
    <button class="btn" disabled={phase !== 'idle'} onclick={() => listen(SLOW_RATE)}>{app.t('audio.slowButton')}</button>
    {#if phase === 'recording'}
      <button class="btn danger" onclick={stop}><Icon name="stop" />{app.t('shadowing.stop')} {seconds}s</button>
    {:else if supported}
      <button class="btn" class:primary={!url} disabled={phase !== 'idle'} onclick={record}><Icon name="mic" />{phase === 'asking' ? app.t('shadowing.allow') : url ? app.t('shadowing.retry') : app.t('shadowing.record')}</button>
    {/if}
  </div>
  {#if sample === 'playing' || sample === 'loading'}
    <button class="btn" onclick={app.stopAudio}>{app.t('shadowing.stopSample')}</button>
  {:else if sample === 'error'}
    <span class="bad-text" role="alert">{app.t('audio.error')}</span>
    {#if audio && text && !speechFallback && 'speechSynthesis' in globalThis}
      <button type="button" class="btn ghost small" onclick={() => { speechFallback = true; app.play('', text); }}>{app.t('audio.fallbackSpeech')}</button>
    {/if}
  {:else if sample === 'unavailable'}
    <span class="hint" role="status">{app.t('audio.unavailable')}</span>
  {/if}
  {#if url && phase === 'idle'}
    <div>{app.t('shadowing.mine')}
      <audio aria-label={app.t('shadowing.mine')} controls src={url} bind:this={replay} onplay={app.stopAudio}></audio>
    </div>
    {#if rate}
      <div class="ratings" role="group" aria-label={app.t('shadowing.rate')}>
        <strong>{app.t('shadowing.rate')}</strong>
        {#each ['again', 'hard', 'good'] as rating}
          <button class="btn" onclick={() => rate?.(rating as Rating)}>{app.t(`shadowing.${rating as Rating}`)}</button>
        {/each}
      </div>
    {/if}
  {/if}
  {#if error}<span class="bad-text" role="alert">{error}</span>{/if}
  <small class="hint">{supported ? app.t('shadowing.privacy') : app.t('shadowing.unsupported')}</small>
</section>

<style>
  .shadow { display: grid; grid-template-columns: minmax(0, 1fr); gap: .75rem; margin-block: 1rem; }
  h3, p { margin: 0; }
  p { font-size: 1.3rem; line-height: 2; }
  .controls, .ratings { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .5rem; }
  .controls .btn:nth-child(3), .ratings strong { grid-column: 1 / -1; }
  .controls .btn, .ratings .btn { padding-inline: .25rem; overflow-wrap: anywhere; }
  .ratings { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .ratings .btn { font-size: .9rem; background: var(--accent-soft); color: var(--accent); border-color: transparent; }
  audio { display: block; width: 100%; margin-top: .4rem; }
</style>
