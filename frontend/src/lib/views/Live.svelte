<script lang="ts">
  import { onMount, onDestroy, tick } from 'svelte';
  import { app } from '../controller.svelte';
  import type { MessageKey } from '../i18n';
  import LiveReviewCard from '../components/LiveReviewCard.svelte';
  import { type LiveTurn, type LiveUI, type Role, type StatusKey, muteLive, stopLive, toggleLive } from '../live';

  const statusMessage = (key: StatusKey): string => app.t(`live.${key}` as MessageKey);
  let status = $state<StatusKey | null>(null);
  let running = $state(false);
  let muted = $state(false);
  let expires = $state(0);
  let retryAt = $state(0);
  let now = $state(Date.now());
  let lines = $state<{ role: Role; text: string }[]>([]);
  let ended = $state<{ sessionId: number; turns: LiveTurn[] } | null>(null);
  let transcript = $state<HTMLDivElement>();
  let follow = true;
  const connected = $derived(running && status === 'msgListening');
  const failed = $derived(status !== null && !['msgConnecting', 'msgListening', 'msgEnded', 'msgExpired'].includes(status));
  const remaining = $derived(Math.max(0, Math.ceil((expires - now) / 1000)));
  const retryRemaining = $derived(Math.max(0, Math.ceil((retryAt - now) / 1000)));
  const clock = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
  const splitClock = (template: string): [string, string] => {
    const i = template.indexOf('{clock}');
    return i < 0 ? [template, ''] : [template.slice(0, i), template.slice(i + '{clock}'.length)];
  };
  const remainingParts = $derived(splitClock(app.t('live.remaining')));
  const retryParts = $derived(splitClock(app.t('live.retryAfter')));

  const missions = ['cafe', 'convenience_store', 'directions', 'self_intro', 'shopping', 'train', 'weekend_plans'];
  let mission = $state('');
  let hide = $state(false);
  const sceneText = (id: string, field: 'title' | 'goal') => app.t(`rolePlay.scenario.${id}.${field}` as MessageKey);

  const ui: LiveUI = {
    get mission() { return mission; },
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
    finished: (sessionId, turns) => { ended = { sessionId, turns }; },
  };

  function toggle(): void {
    if (!running) {
      if (retryAt > Date.now()) return;
      expires = 0;
      retryAt = 0;
      ended = null;
    }
    toggleLive(ui);
  }
  onMount(() => {
    const timer = setInterval(() => { now = Date.now(); }, 1000);
    return () => clearInterval(timer);
  });
  onDestroy(stopLive);
</script>

<h2>{app.t('live.title')}</h2>
<p class="muted center">{app.t('live.subtitle')}</p>

<section class="card voice-panel" aria-label={app.t('live.panelAria')}>
  <label class="field">{app.t('live.mission')}
    <select bind:value={mission} disabled={running} onchange={() => { status = null; }}>
      <option value="">{app.t('live.free')}</option>
      {#each missions as id}<option value={id}>{sceneText(id, 'title')}</option>{/each}
    </select>
  </label>
  {#if mission}
    <p>{sceneText(mission, 'goal')}</p>
    <p class="hint">{app.t('live.opening')}</p>
    <p class="hint">{app.t('live.startersPrivacy')}</p>
  {/if}
  <span class="voice-icon" class:active={connected && !muted} aria-hidden="true">{muted ? 'Ⅱ' : 'あ'}</span>
  <p class="voice-status" role="status">{muted ? app.t('live.msgMuted') : status ? statusMessage(status) : app.t('live.msgReady')}</p>
  {#if running && expires}<p class="hint">{remainingParts[0]}<strong>{clock(remaining)}</strong>{remainingParts[1]}</p>{/if}
  {#if retryRemaining > 0}<p class="hint">{retryParts[0]}<strong>{clock(retryRemaining)}</strong>{retryParts[1]}</p>{/if}
  <div class="controls">
    {#if connected}
      <button class="btn" aria-pressed={muted} onclick={() => { muted = !muted; muteLive(muted); }}>{muted ? app.t('live.btnUnmute') : app.t('live.btnMute')}</button>
    {/if}
    <button class="btn" class:primary={!running} class:danger={running} disabled={retryRemaining > 0} onclick={toggle}>{running ? (connected ? app.t('live.btnStop') : app.t('live.btnCancel')) : failed ? app.t('live.btnRetry') : lines.length ? app.t('live.btnNew') : app.t('live.btnStart')}</button>
  </div>
  <p class="hint">{app.t('live.limitNote')}</p>
</section>

{#if ended && !running}
  {#key ended.sessionId}<LiveReviewCard sessionId={ended.sessionId} turns={ended.turns} />{/key}
{/if}

{#if !mission && !running && !lines.length}
  <section class="card starters">
    <h3>{app.t('live.startersTitle')}</h3>
    <p lang="ja">「こんにちは。日本語を練習したいです。」</p>
    <p>{app.t('live.startersHint')}</p>
    <p class="hint">{app.t('live.startersPrivacy')}</p>
  </section>
{/if}

<section aria-label={app.t('live.transcriptAria')}>
  <div class="transcript-head"><h3>{app.t('live.transcriptTitle')}</h3><span class="hint">{app.t('live.transcriptNote')}</span></div>
  <button class="btn" onclick={() => hide = !hide}>{app.t(hide ? 'live.show' : 'live.hide')}</button>
  {#if !hide}
  <div class="transcript live-transcript" bind:this={transcript} role="log" aria-label={app.t('live.transcriptLogAria')} aria-live="polite" onscroll={() => { if (!transcript) return; follow = transcript.scrollHeight - transcript.scrollTop - transcript.clientHeight < 64; }}>
    {#each lines as line}
      <p class={line.role}><small>{line.role === 'user' ? app.t('live.roleUser') : app.t('live.roleAi')}</small>{line.text}</p>
    {:else}
      <p class="muted empty">{connected ? app.t('live.emptyConnected') : app.t('live.emptyIdle')}</p>
    {/each}
  </div>
  {/if}
</section>

<style>
  .voice-panel { text-align: center; margin-top: 1rem; }
  .voice-icon { display: grid; place-items: center; margin: .25rem auto 1rem; width: 4.5rem; height: 4.5rem; border-radius: 50%; background: var(--surface-2); color: var(--ink-2); font-size: 2rem; }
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
