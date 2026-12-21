<script lang="ts">
  import { SLOW_RATE, type AudioStatus } from '../audio.ts';
  import { app } from '../controller.svelte';
  import type { MessageKey } from '../i18n';
  import Icon from './Icon.svelte';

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
  const messages: Record<AudioStatus, MessageKey | ''> = {
    idle: '',
    loading: 'audio.loading',
    playing: 'audio.playing',
    ended: 'audio.ended',
    error: 'audio.error',
    unavailable: 'audio.unavailable',
  };
  const key = $derived(status === 'playing' && slow ? 'audio.playingSlow' : messages[status]);
  const message = $derived(key ? app.t(key) : '');
</script>

<span class="audio-control">
  <span class="audio-buttons">
    <button type="button" class="audio" class:big aria-label={status === 'error' ? app.t('audio.retryAria') : app.t('audio.playAria')} onclick={() => { speechFallback = false; app.play(audio, text); }}><Icon name="speaker" /></button>
    <button type="button" class="audio slow" class:active={slow && status === 'playing'} aria-label={app.t('audio.slowAria')} title={app.t('audio.slowTitle')} onclick={() => { speechFallback = false; app.play(audio, text, SLOW_RATE); }}>{app.t('audio.slowButton')}</button>
  </span>
  {#if message}<span class="small" class:bad-text={status === 'error'} role="status">{message}</span>{/if}
  {#if status === 'error' && audio && text && !speechFallback && 'speechSynthesis' in globalThis}
    <button type="button" class="btn ghost small" onclick={() => { speechFallback = true; app.play('', text); }}>{app.t('audio.fallbackSpeech')}</button>
  {/if}
</span>
