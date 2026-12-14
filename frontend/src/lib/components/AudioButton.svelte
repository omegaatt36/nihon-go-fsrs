<script lang="ts">
  import { SLOW_RATE } from '../audio.ts';
  import { app } from '../controller.svelte';

  let { audio = '', text = '', big = false }: { audio?: string; text?: string; big?: boolean } = $props();
  const mine = $derived(app.audioState.audio === audio && app.audioState.text === text);
  const status = $derived(mine ? app.audioState.status : 'idle');
  const slow = $derived(mine && app.audioState.rate < 1);
  const message = $derived(status === 'loading' ? '音訊載入中…' : status === 'playing' ? (slow ? '慢速播放中…' : '播放中…') : status === 'error' ? '無法播放，請重試' : status === 'ended' ? '播放完成' : '');
</script>

<span class="audio-control">
  <span class="audio-buttons">
    <button type="button" class="audio" class:big aria-label={status === 'error' ? '重試播放發音' : '播放發音'} onclick={() => app.play(audio, text)}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M11 5 6 9H3v6h3l5 4z" fill="currentColor" />
        <path d="M15.5 8.5a5 5 0 0 1 0 7M18.5 5.5a9 9 0 0 1 0 13" />
      </svg>
    </button>
    <button type="button" class="audio slow" class:active={slow && status === 'playing'} aria-label="慢速播放發音" title="慢速播放" onclick={() => app.play(audio, text, SLOW_RATE)}>慢</button>
  </span>
  {#if message}<span class="small" class:bad-text={status === 'error'} role="status">{message}</span>{/if}
</span>
