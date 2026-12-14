<script lang="ts">
  import { SLOW_RATE } from '../audio.ts';
  import { app } from '../controller.svelte';

  let { audio = '', text = '', big = false }: { audio?: string; text?: string; big?: boolean } = $props();
  let speechFallback = $state(false);
  $effect(() => {
    void audio;
    void text;
    speechFallback = false;
  });
  const activeAudio = $derived(speechFallback ? '' : audio);
  const mine = $derived(app.audioState.audio === activeAudio && app.audioState.text === text);
  const status = $derived(mine ? app.audioState.status : 'idle');
  const slow = $derived(mine && app.audioState.rate < 1);
  const message = $derived(
    status === 'loading'
      ? app.t('audio.loading')
      : status === 'playing'
        ? (slow ? app.t('audio.playingSlow') : app.t('audio.playing'))
        : status === 'error'
          ? app.t('audio.error')
          : status === 'ended'
            ? app.t('audio.ended')
            : '',
  );
</script>

<span class="audio-control">
  <span class="audio-buttons">
    <button type="button" class="audio" class:big aria-label={status === 'error' ? app.t('audio.retryAria') : app.t('audio.playAria')} onclick={() => { speechFallback = false; app.play(audio, text); }}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M11 5 6 9H3v6h3l5 4z" fill="currentColor" />
        <path d="M15.5 8.5a5 5 0 0 1 0 7M18.5 5.5a9 9 0 0 1 0 13" />
      </svg>
    </button>
    <button type="button" class="audio slow" class:active={slow && status === 'playing'} aria-label={app.t('audio.slowAria')} title={app.t('audio.slowTitle')} onclick={() => { speechFallback = false; app.play(audio, text, SLOW_RATE); }}>{app.t('audio.slowButton')}</button>
  </span>
  {#if message}<span class="small" class:bad-text={status === 'error'} role="status">{message}</span>{/if}
  {#if status === 'error' && audio && text && !speechFallback && 'speechSynthesis' in globalThis}
    <button type="button" class="btn ghost small" onclick={() => { speechFallback = true; app.play('', text); }}>{app.t('audio.fallbackSpeech')}</button>
  {/if}
</span>
