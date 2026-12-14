<script lang="ts">
  import { onDestroy } from 'svelte';
  import { api, userMessage } from '../api';
  import { app } from '../controller.svelte';
  import type { PronounceResult } from '../models';
  import { Recorder, canRecord } from '../recorder';

  // Reads `text` aloud and scores it; `kana` is its reading when the caller knows it.
  let { text, kana = '' }: { text: string; kana?: string } = $props();
  let phase = $state<'idle' | 'recording' | 'scoring'>('idle');
  let result = $state<PronounceResult | null>(null);
  let error = $state('');
  let recorder: Recorder | null = null;
  let disposed = false;
  onDestroy(() => { disposed = true; recorder?.cancel(); });

  async function record(): Promise<void> {
    error = '';
    result = null;
    if (!canRecord()) { error = '這個瀏覽器無法錄音，請以支援麥克風的瀏覽器開啟 HTTPS 網址。'; return; }
    const take = new Recorder();
    recorder = take;
    try { await take.start(); }
    catch (err) {
      recorder = null;
      const name = err instanceof DOMException ? err.name : '';
      error = name === 'NotAllowedError' || name === 'NotFoundError' ? '無法取得麥克風，請檢查瀏覽器權限。' : '無法開始錄音，請再試一次。';
      return;
    }
    if (disposed) { take.cancel(); return; }
    phase = 'recording';
    const wav = await take.result;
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
      if (!disposed) error = userMessage(err);
    } finally {
      if (!disposed) phase = 'idle';
    }
  }
</script>

{#if app.config?.SpeakEnabled}
  <section class="speak" aria-live="polite">
    {#if phase === 'recording'}
      <button type="button" class="btn danger block" onclick={() => recorder?.stop()}>● 錄音中，說完按這裡</button>
      <p class="hint">念出「<span lang="ja">{text}</span>」，最長 10 秒。</p>
    {:else}
      <button type="button" class="btn block" disabled={phase === 'scoring'} onclick={record}>{phase === 'scoring' ? '評分中…' : result ? '🎙 再念一次' : '🎙 跟讀評分'}</button>
    {/if}
    {#if result}
      {#if result.Scored}
        <p class="speak-score" class:good={result.Score >= 80}><strong>{result.Score}</strong> 分</p>
        <p class="speak-marks" lang="ja" aria-label="逐字比對">
          {#each result.Marks ?? [] as mark}
            <span class={mark.Status} title={mark.Status === 'wrong' ? `聽起來像「${mark.Heard}」` : mark.Status === 'missing' ? '沒有聽到' : mark.Status === 'extra' ? '多出來的音' : ''}>{mark.Text}{#if mark.Status === 'wrong'}<small>{mark.Heard}</small>{/if}</span>
          {/each}
        </p>
        <p class="hint">紅字是念錯的音（小字是聽到的），刪除線是沒聽到，灰色是多出來的音。</p>
      {:else}
        <p class="hint">這句的讀音無法自動比對（例如含有數字），只列出聽到的內容。</p>
      {/if}
      <p class="hint">聽到：<span lang="ja">{result.Heard || '（沒有聽到日語）'}</span></p>
    {/if}
    {#if error}<p class="notice bad" role="alert">{error}</p>{/if}
    {#if !result && phase === 'idle' && !error}<p class="hint">錄音會送交 Gemini 轉成假名，再由系統比對讀音；AI 聽寫可能有誤。</p>{/if}
  </section>
{/if}
