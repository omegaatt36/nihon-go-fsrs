<script lang="ts">
  import { onDestroy, tick } from 'svelte';
  import { api, userMessage } from '../api';
  import AudioButton from '../components/AudioButton.svelte';
  import Ruby from '../components/Ruby.svelte';
  import { app } from '../controller.svelte';
  import type { MessageKey } from '../i18n';
  import type { RolePlayCourse, RolePlayData, RolePlayHint, RolePlayTurn, Segment } from '../models';

  interface Line {
    role: 'partner' | 'learner';
    text: string;
    reading?: string;
    furigana?: Segment[] | null;
    translation?: string;
    corrected?: string;
    correctedTranslation?: string;
    feedback?: string;
    /** The saved correction's id, once the learner added it to the sentence drill. */
    savedId?: number;
    saving?: boolean;
  }

  const DIALOGUE_SCENE = 'lesson_dialogue';
  const WEAK_SCENE = 'weak_words';

  let { data }: { data: RolePlayData } = $props();
  let scene = $state<string | null>(null);
  let lines = $state<Line[]>([]);
  let hints = $state<RolePlayHint[]>([]);
  let message = $state('');
  let turnsLeft = $state(0);
  let ended = $state(false);
  let goalMet = $state(false);
  let loading = $state(false);
  let error = $state('');
  let showTranslation = $state(true);
  /** The target words the learner has used so far in the weak words scene. */
  let used = $state<string[]>([]);
  const targets = $derived(scene === WEAK_SCENE ? data.WeakWords ?? [] : []);
  let course = $state(0);
  $effect.pre(() => { course = data.Courses?.[0]?.ID ?? 0; });
  const scope = $derived<RolePlayCourse | undefined>(data.Courses?.find((c) => c.ID === course));
  const lessonName = (c: RolePlayCourse) => c.LessonTitle || app.t('course.lessonTitle', { number: c.Lesson });
  let log: HTMLDivElement | undefined = $state();
  let disposed = false;
  onDestroy(() => { disposed = true; });

  const sceneText = (id: string, part: 'title' | 'goal') => app.t(`rolePlay.scenario.${id}.${part}` as MessageKey);
  // A link from a lesson's dialogue opens the scene that replays it, and one from a summary the weak words scene.
  let started = false;
  $effect(() => {
    if (started) return;
    if (!(data.Start === DIALOGUE_SCENE && scope?.Dialogue) && !(data.Start === WEAK_SCENE && data.WeakWords?.length)) return;
    started = true;
    void start(data.Start);
  });

  async function request(text: string): Promise<RolePlayTurn | null> {
    const body = { scenario: scene, lines: lines.map(({ role, text }) => ({ role, text })), message: text, course, targets: targets.map((t) => t.Key) };
    loading = true;
    error = '';
    try {
      const response = await api('/ui/api/role-play/turn', new Blob([JSON.stringify(body)], { type: 'application/json' }));
      if (response.view !== 'role_play_turn') throw new Error('unexpected role-play turn');
      return disposed ? null : response.data;
    } catch (err) {
      if (!disposed) error = userMessage(err, app.locale);
      return null;
    } finally {
      if (!disposed) loading = false;
    }
  }

  function show(turn: RolePlayTurn): void {
    lines.push({ role: 'partner', text: turn.Reply, reading: turn.Reading, furigana: turn.Furigana, translation: turn.Translation });
    hints = turn.Hints ?? [];
    turnsLeft = turn.TurnsLeft;
    ended = turn.Ended;
    goalMet = turn.GoalMet;
    void tick().then(() => log?.scrollTo({ top: log.scrollHeight }));
  }

  async function start(id: string): Promise<void> {
    scene = id;
    lines = [];
    hints = [];
    message = '';
    ended = false;
    goalMet = false;
    used = [];
    turnsLeft = data.MaxTurns;
    const turn = await request('');
    if (turn) show(turn);
  }

  async function send(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    const text = message.trim();
    if (!text || loading || ended) return;
    const turn = await request(text);
    if (!turn) return;
    lines.push({ role: 'learner', text, corrected: turn.Corrected, correctedTranslation: turn.CorrectedTranslation, feedback: turn.Feedback });
    used = [...new Set([...used, ...(turn.UsedTargets ?? [])])];
    message = '';
    show(turn);
  }

  async function toggleSaved(line: Line): Promise<void> {
    if (line.saving || !line.corrected) return;
    line.saving = true;
    error = '';
    try {
      if (line.savedId) {
        await api('/ui/api/corrections/delete', new URLSearchParams({ id: String(line.savedId) }));
        line.savedId = undefined;
      } else {
        const response = await api('/ui/api/corrections', new URLSearchParams({ said: line.text, ja: line.corrected, zh: line.correctedTranslation ?? '', note: line.feedback ?? '' }));
        if (response.view !== 'correction') throw new Error('unexpected correction reply');
        line.savedId = response.data.ID;
      }
    } catch (err) {
      if (!disposed) error = userMessage(err, app.locale);
    } finally {
      line.saving = false;
    }
  }

  function leave(): void {
    scene = null;
    lines = [];
    error = '';
  }
</script>

<h2>{app.t('rolePlay.title')}</h2>

{#if !scene}
  <p class="muted center">{app.t('rolePlay.subtitle')}</p>
  {#if data.Courses?.length}
    <label class="field">{app.t('rolePlay.scopeLabel')}
      <select bind:value={course}>
        {#each data.Courses as c (c.ID)}<option value={c.ID}>{app.t('rolePlay.scopeCourse', { book: c.Title, lesson: lessonName(c) })}</option>{/each}
        <option value={0}>{app.t('rolePlay.scopeNone')}</option>
      </select>
    </label>
  {/if}
  <div class="role-play-scenes">
    {#if data.WeakWords?.length}
      <button type="button" class="card role-play-scene" onclick={() => start(WEAK_SCENE)}>
        <strong>{sceneText(WEAK_SCENE, 'title')}</strong>
        <span class="hint">{sceneText(WEAK_SCENE, 'goal')}</span>
        <span class="hint" lang={app.targetLang}>{data.WeakWords.map((w) => w.Text).join('、')}</span>
      </button>
    {/if}
    {#if scope?.Dialogue}
      <button type="button" class="card role-play-scene" onclick={() => start(DIALOGUE_SCENE)}>
        <strong>{sceneText(DIALOGUE_SCENE, 'title')}</strong>
        <span class="hint">{sceneText(DIALOGUE_SCENE, 'goal')}</span>
      </button>
    {/if}
    {#each data.Scenarios as id (id)}
      <button type="button" class="card role-play-scene" onclick={() => start(id)}>
        <strong>{sceneText(id, 'title')}</strong>
        <span class="hint">{sceneText(id, 'goal')}</span>
      </button>
    {/each}
  </div>
  <p class="hint">{app.t('rolePlay.privacy')}</p>
{:else}
  <section class="card role-play-head">
    <strong>{sceneText(scene, 'title')}</strong>
    <p class="hint">{app.t('rolePlay.goal', { goal: sceneText(scene, 'goal') })}</p>
    {#if scope}<p class="hint">{app.t('rolePlay.scopeNote', { lesson: lessonName(scope) })}</p>{/if}
    {#if targets.length}
      <div class="role-play-targets" role="list" aria-label={app.t('rolePlay.targetsAria')}>
        {#each targets as target (target.Key)}
          {@const done = used.includes(target.Key)}
          <span class="chip" class:done role="listitem" lang={app.targetLang}>{done ? '✓ ' : ''}{target.Text}</span>
        {/each}
      </div>
    {/if}
    <label class="role-play-toggle"><input type="checkbox" bind:checked={showTranslation} /> {app.t('rolePlay.showTranslation')}</label>
  </section>

  <div class="transcript role-play-log" bind:this={log} role="log" aria-label={app.t('rolePlay.logAria')} aria-live="polite">
    {#each lines as line}
      {#if line.role === 'partner'}
        <div class="model">
          <small>{app.t('rolePlay.partner')}</small>
          <p lang={app.targetLang}>{#if line.furigana}<Ruby segments={line.furigana} />{:else}{line.text}{/if} <AudioButton text={line.text} /></p>
          {#if !line.furigana && line.reading && line.reading !== line.text}<p class="hint" lang={app.targetLang}>{line.reading}</p>{/if}
          {#if showTranslation && line.translation}<p class="hint">{line.translation}</p>{/if}
        </div>
      {:else}
        <div class="user">
          <small>{app.t('rolePlay.you')}</small>
          <p lang={app.targetLang}>{line.text}</p>
          {#if line.corrected}
            <p class="role-play-fix"><span lang={app.targetLang}>{app.t('rolePlay.corrected', { text: line.corrected })}</span> <AudioButton text={line.corrected} />{#if showTranslation && line.correctedTranslation}<br /><span class="hint">{line.correctedTranslation}</span>{/if}{#if line.feedback}<br /><span class="hint">{line.feedback}</span>{/if}</p>
            {#if data.SaveCorrections && line.correctedTranslation}
              <button type="button" class="btn role-play-save" aria-pressed={Boolean(line.savedId)} disabled={line.saving} onclick={() => toggleSaved(line)}>{line.savedId ? app.t('rolePlay.savedCorrection') : app.t('rolePlay.saveCorrection')}</button>
            {/if}
          {/if}
        </div>
      {/if}
    {:else}
      <p class="muted empty">{loading ? app.t('rolePlay.starting') : ''}</p>
    {/each}
  </div>

  {#if error}<p class="notice bad" role="alert">{error}</p>{/if}

  {#if ended}
    <p class="notice" class:good={goalMet}>{goalMet ? app.t('rolePlay.goalMet') : app.t('rolePlay.outOfTurns')}{#if targets.length} {app.t('rolePlay.targetsUsed', { used: used.length, total: targets.length })}{/if}</p>
    <div class="role-play-actions">
      <button type="button" class="btn primary" onclick={() => scene && start(scene)}>{app.t('rolePlay.again')}</button>
      <button type="button" class="btn" onclick={leave}>{app.t('rolePlay.otherScene')}</button>
    </div>
  {:else if lines.length}
    {#if hints.length}
      <div class="role-play-hints" aria-label={app.t('rolePlay.hintsAria')}>
        <span class="hint">{app.t('rolePlay.hints')}</span>
        {#each hints as hint}
          <button type="button" class="btn role-play-hint" disabled={loading} title={hint.Meaning} onclick={() => { message = hint.Text; }}>
            <span lang={app.targetLang}>{#if hint.Furigana}<Ruby segments={hint.Furigana} />{:else}{hint.Text}{/if}</span>{#if !hint.Furigana && hint.Reading && hint.Reading !== hint.Text}<small lang={app.targetLang}>{hint.Reading}</small>{/if}{#if showTranslation && hint.Meaning}<small>{hint.Meaning}</small>{/if}
          </button>
        {/each}
      </div>
    {/if}
    <form class="role-play-form" onsubmit={send}>
      <label class="field">{app.t('rolePlay.inputLabel')}
        <textarea lang={app.targetLang} rows="2" maxlength="200" bind:value={message} placeholder={app.t('rolePlay.placeholder')} disabled={loading}></textarea>
      </label>
      <p class="hint">{app.t('rolePlay.turnsLeft', { count: turnsLeft })}</p>
      <div class="role-play-actions">
        <button type="submit" class="btn primary" disabled={loading || !message.trim()}>{loading ? app.t('rolePlay.sending') : app.t('rolePlay.send')}</button>
        <button type="button" class="btn" disabled={loading} onclick={leave}>{app.t('rolePlay.otherScene')}</button>
      </div>
    </form>
  {:else if error}
    <div class="role-play-actions">
      <button type="button" class="btn primary" onclick={() => scene && start(scene)}>{app.t('rolePlay.retry')}</button>
      <button type="button" class="btn" onclick={leave}>{app.t('rolePlay.otherScene')}</button>
    </div>
  {/if}
{/if}

<style>
  .role-play-scenes { display: grid; gap: var(--space-2); margin-top: var(--space-4); }
  .role-play-scene { display: grid; gap: var(--space-1); text-align: left; font: inherit; color: inherit; cursor: pointer; margin: 0; }
  .role-play-head { display: grid; gap: var(--space-1); }
  .role-play-toggle { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-label); }
  .role-play-log { max-height: min(55dvh, var(--tg-viewport-height, 100dvh) * .55); overflow-y: auto; overflow-wrap: anywhere; padding: var(--space-1); }
  .role-play-log > div { padding: var(--space-2) var(--space-3); border-radius: var(--radius); max-width: 88%; }
  .role-play-log > div p { margin: var(--space-1) 0; padding: 0; max-width: none; background: none; border: 0; }
  .role-play-log .empty { text-align: center; max-width: 100%; }
  .role-play-fix { font-size: var(--text-label); color: var(--ink-2); }
  .role-play-hints { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin: var(--space-3) 0; }
  .role-play-save { margin-top: var(--space-1); }
  .role-play-hint { display: grid; gap: .1rem; text-align: left; }
  .role-play-hint small { color: var(--ink-2); }
  .role-play-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: var(--space-3) 0; }
  .role-play-actions .btn { flex: 1; }
  .role-play-targets { display: flex; flex-wrap: wrap; gap: var(--space-1); }
  .role-play-targets .done { background: var(--good-soft); color: var(--good); }
</style>
