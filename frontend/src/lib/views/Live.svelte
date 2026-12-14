<script lang="ts">
  import { onMount, onDestroy, tick } from 'svelte';
  import { type LiveUI, type Role, type StatusKey, muteLive, stopLive, toggleLive } from '../live';

  const MESSAGES: Record<StatusKey, string> = {
    msgUnsupported: '這個瀏覽器無法使用語音。請以支援麥克風的瀏覽器開啟 HTTPS 網址。',
    msgTimeout: '連線等候逾時，請檢查網路後重試。',
    msgConnecting: '正在準備麥克風與連線，請允許麥克風權限…',
    msgListening: '已連線，開口說話就能開始。',
    msgEnded: '對話已結束，麥克風已關閉。',
    msgExpired: '本次時間已到，麥克風已關閉。',
    msgMicDenied: '無法取得麥克風。請檢查瀏覽器權限，並確認裝置已連接。',
    msgForbidden: '此帳號無法使用 AI 對話，請以獲授權的帳號登入。',
    msgLimited: '目前已有對話或已達用量上限。結束對話後，名額仍會保留至本次 15 分鐘到期，請稍後再試。',
    msgTokenFailed: '暫時無法開始對話，請稍後再試。',
    msgError: '語音連線中斷，麥克風已關閉。請檢查網路後重試。',
  };
  let status = $state<StatusKey | null>(null);
  let running = $state(false);
  let muted = $state(false);
  let expires = $state(0);
  let retryAt = $state(0);
  let now = $state(Date.now());
  let lines = $state<{ role: Role; text: string }[]>([]);
  let transcript: HTMLDivElement;
  let follow = true;
  const connected = $derived(running && status === 'msgListening');
  const failed = $derived(status !== null && !['msgConnecting', 'msgListening', 'msgEnded', 'msgExpired'].includes(status));
  const remaining = $derived(Math.max(0, Math.ceil((expires - now) / 1000)));
  const retryRemaining = $derived(Math.max(0, Math.ceil((retryAt - now) / 1000)));
  const clock = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;

  const ui: LiveUI = {
    status(key) {
      if (key === 'msgListening' && status !== key) {
        lines = [];
        follow = true;
      }
      status = key;
    },
    running(on) { running = on; if (!on) muted = false; },
    expires: (at) => { expires = at; now = Date.now(); },
    retryAfter: (at) => { retryAt = at; now = Date.now(); },
    transcript(role, text, fresh) {
      if (fresh || !lines.length) lines.push({ role, text });
      else lines[lines.length - 1].text += text;
      if (follow) void tick().then(() => transcript?.scrollTo({ top: transcript.scrollHeight }));
    },
  };

  function toggle(): void {
    if (!running) {
      if (retryAt > Date.now()) return;
      expires = 0;
      retryAt = 0;
    }
    toggleLive(ui);
  }
  onMount(() => {
    const timer = setInterval(() => { now = Date.now(); }, 1000);
    return () => clearInterval(timer);
  });
  onDestroy(stopLive);
</script>

<h2>AI 日語對話</h2>
<p class="muted center">從今天練過的內容，開始一段日語對話。</p>

<section class="card voice-panel" aria-label="語音控制">
  <span class="voice-icon" class:active={connected && !muted} aria-hidden="true">{muted ? 'Ⅱ' : 'あ'}</span>
  <p class="voice-status" role="status">{muted ? '麥克風已靜音，仍可聽 AI 說話。' : status ? MESSAGES[status] : '準備好了嗎？先從一句簡單的問候開始。'}</p>
  {#if running && expires}<p class="hint">本次剩餘 <strong>{clock(remaining)}</strong></p>{/if}
  {#if retryRemaining > 0}<p class="hint">可在 <strong>{clock(retryRemaining)}</strong> 後重試。</p>{/if}
  <div class="controls">
    {#if connected}
      <button class="btn" aria-pressed={muted} onclick={() => { muted = !muted; muteLive(muted); }}>{muted ? '開啟麥克風' : '靜音麥克風'}</button>
    {/if}
    <button class="btn" class:primary={!running} class:danger={running} disabled={retryRemaining > 0} onclick={toggle}>{running ? connected ? '結束對話' : '取消連線' : failed ? '重新嘗試' : lines.length ? '開始新對話' : '開始語音對話'}</button>
  </div>
  <p class="hint">每次最多 15 分鐘。結束後名額仍保留至到期；離開此頁會關閉麥克風。</p>
</section>

{#if !running && !lines.length}
  <section class="card starters">
    <h3>不知道說什麼？試著說</h3>
    <p lang="ja">「こんにちは。日本語を練習したいです。」</p>
    <p>也可以用中文說「幫我複習今天的單字」，或請 AI 說慢一點、給你提示。</p>
    <p class="hint">建議戴上耳機。語音與選用的學習摘要會送交 Gemini；AI 的解釋可能有誤。</p>
  </section>
{/if}

<section aria-label="對話逐字稿">
  <div class="transcript-head"><h3>對話紀錄</h3><span class="hint">對話文字會儲存供管理員調整 AI 提示；畫面上開始新對話會清除</span></div>
  <div class="transcript live-transcript" bind:this={transcript} role="log" aria-label="語音逐字稿" aria-live="polite" onscroll={() => { follow = transcript.scrollHeight - transcript.scrollTop - transcript.clientHeight < 64; }}>
    {#each lines as line}
      <p class={line.role}><small>{line.role === 'user' ? '你' : 'AI 老師'}</small>{line.text}</p>
    {:else}
      <p class="muted empty">{connected ? '正在聆聽，你說的話與 AI 回覆會出現在這裡。' : '連線後會顯示你與 AI 的對話文字。'}</p>
    {/each}
  </div>
</section>

<style>
  .voice-panel { text-align: center; margin-top: 1rem; }
  .voice-icon { display: grid; place-items: center; margin: .25rem auto 1rem; width: 4.5rem; height: 4.5rem; border-radius: 50%; background: var(--surface-2); color: var(--muted); font-size: 2rem; }
  .voice-icon.active { background: var(--accent-soft); color: var(--accent); box-shadow: 0 0 0 .4rem var(--surface-2); }
  .voice-status { min-height: 3em; overflow-wrap: anywhere; }
  .controls { display: flex; flex-wrap: wrap; justify-content: center; gap: .6rem; margin: 1rem 0; }
  .controls .btn { flex: 1; }
  .starters { margin-top: 1rem; }
  .starters p { margin-top: .75rem; }
  .transcript-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: .5rem; margin-top: 1.5rem; }
  .live-transcript { max-height: 50vh; overflow-y: auto; overflow-wrap: anywhere; scroll-behavior: auto; padding: .25rem; }
  .live-transcript .empty { max-width: 100%; text-align: center; }
</style>
