<script lang="ts">
  import { onMount, onDestroy, tick } from 'svelte';
  import type { Mission } from '../models';
  import { onBackground } from '../telegram';
  import { app } from '../controller.svelte';
  import type { MessageKey } from '../i18n';
  import Icon from '../components/Icon.svelte';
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

  let { data }: { data: { Missions: Mission[]; Selected: string } } = $props();
  let mission = $state('');
  onMount(() => { mission = data.Selected; });
  const recommended = $derived(data.Missions[0]);
  const plan = $derived(data.Missions.find(p => p.ID === mission));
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
    toggleLive(ui, app.speechVoice);
  }
  onMount(() => {
    const timer = setInterval(() => { now = Date.now(); }, 1000);
    return () => clearInterval(timer);
  });
  onMount(() => onBackground(stopLive));
  onDestroy(stopLive);
</script>

<h2>{app.t('live.title')}</h2>
<p class="muted center">{app.t('live.subtitle')}</p>

<section class="card voice-panel" aria-label={app.t('live.panelAria')}>
  {#if recommended && !running && mission !== recommended.ID}
    <button class="btn block" onclick={() => { mission = recommended.ID; status = null; }}>
      {app.t('live.suggested')} · {sceneText(recommended.ID, 'title')}
    </button>
  {/if}
  <label class="field">{app.t('live.mission')}
    <select bind:value={mission} disabled={running} onchange={() => { status = null; }}>
      <option value="">{app.t('live.free')}</option>
      {#each data.Missions as item}<option value={item.ID}>{sceneText(item.ID, 'title')}</option>{/each}
    </select>
  </label>
  {#if mission}
    <p>{sceneText(mission, 'goal')}</p>
    {#if plan && (plan.Targets.length || plan.Pattern)}
      <details>
        <summary>{app.t('live.targets')} · {plan.Targets.length}{#if plan.Pattern} · <span lang={app.targetLang}>{plan.Pattern}</span>{/if}</summary>
        {#each plan.Targets as target}
          <p><strong lang={app.targetLang}>{target.Text}</strong>
            {#if target.Weak}<span class="chip">{app.t('live.weak')}</span>{/if}
            {#if target.Due}<span class="chip">{app.t('live.due')}</span>{/if}
            {#if target.Wrong}<small>{app.t('live.misses', { n: target.Wrong })}</small>{/if}
          </p>
        {/each}
      </details>
    {/if}
    <p class="hint">{app.t('live.opening')}</p>
  {/if}
  {#if !running}<p class="hint privacy">{app.t('live.startersPrivacy')}</p>{/if}
  <div class="voice-state">
    <span class="voice-icon" class:active={connected && !muted} aria-hidden="true">{#if muted}Ⅱ{:else if app.targetLang === 'ja'}あ{:else}<Icon name="mic" />{/if}</span>
    <p class="voice-status" role="status">{muted ? app.t('live.msgMuted') : status ? statusMessage(status) : app.t('live.msgReady')}</p>
  </div>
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

{#if data.Selected && !running && lines.length}
  <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('home.day.title')}</button>
{/if}

{#if !mission && !running && !lines.length}
  <section class="card starters">
    <h3>{app.t('live.startersTitle')}</h3>
    {#if app.greeting}<p lang={app.targetLang}>「{app.greeting}」</p>{/if}
    <p>{app.t('live.startersHint')}</p>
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
  .voice-panel { text-align: center; margin-top: var(--space-4); }
  .voice-panel .field { text-align: start; margin: 0 0 var(--space-2); }
  .voice-panel summary { min-height: 2.75rem; padding-block: var(--space-2); }
  .privacy { text-align: start; margin-top: var(--space-3); }
  .voice-state { display: flex; align-items: center; justify-content: center; gap: var(--space-3); margin-top: var(--space-4); }
  .voice-icon { display: grid; place-items: center; flex: none; width: 2.75rem; height: 2.75rem; border-radius: 50%; background: var(--surface-2); color: var(--ink-2); font-size: 1.35rem; }
  .voice-icon.active { background: var(--accent-soft); color: var(--accent); box-shadow: 0 0 0 .4rem var(--surface-2); }
  .voice-status { text-align: start; overflow-wrap: anywhere; }
  .controls { display: flex; flex-wrap: wrap; justify-content: center; gap: var(--space-2); margin: var(--space-4) 0; }
  .controls .btn { flex: 1 1 0; padding-inline: var(--space-2); overflow-wrap: anywhere; }
  .starters { margin-top: var(--space-4); }
  .starters p { margin-top: var(--space-3); }
  .transcript-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: var(--space-2); margin-top: var(--space-6); }
  .live-transcript { max-height: min(50dvh, var(--tg-viewport-height, 100dvh) * .5); overflow-y: auto; overflow-wrap: anywhere; scroll-behavior: auto; padding: var(--space-1); }
  .live-transcript .empty { max-width: 100%; text-align: center; }
</style>
