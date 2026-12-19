<script lang="ts">
  // A lesson's textbook dialogue: read it, shadow it line by line, or hear a
  // line and pick the one that comes next. Nothing here is graded or saved;
  // the dialogue is the learner's own data and stays on their server.
  import { app } from '../controller.svelte';
  import { nextLineQuestions, type NextLineQuestion } from '../dialogue';
  import type { DialogueLine } from '../models';
  import AudioButton from './AudioButton.svelte';
  import Shadowing from './Shadowing.svelte';

  let { lines, rolePlay }: { lines: DialogueLine[]; rolePlay?: () => void } = $props();

  let mode = $state<'read' | 'shadow' | 'next'>('read');
  let showTranslation = $state(true);
  let at = $state(0);
  let questions = $state<NextLineQuestion[]>([]);
  let picked = $state<number | null>(null);
  let correct = $state(0);
  let showPrompt = $state(false);
  let settled = $state(false);
  const drillable = $derived(nextLineQuestions(lines).length > 0);
  const question = $derived(questions[at]);

  function startShadow(): void {
    at = 0;
    settled = false;
    mode = 'shadow';
  }

  function startNext(): void {
    questions = nextLineQuestions(lines);
    at = 0;
    correct = 0;
    picked = null;
    showPrompt = false;
    mode = 'next';
    playPrompt();
  }

  function playPrompt(): void {
    const q = questions[at];
    if (q) app.play(lines[q.prompt].Audio ?? '', lines[q.prompt].JA);
  }

  function pick(i: number): void {
    if (picked !== null || !question) return;
    picked = i;
    showPrompt = true;
    if (i === question.answer) correct++;
  }

  function advance(): void {
    at++;
    picked = null;
    showPrompt = false;
    playPrompt();
  }

  function close(): void {
    app.stopAudio();
    mode = 'read';
  }

  const who = (line: DialogueLine) => line.Speaker || '—';
</script>

<section class="dialogue">
  <h3>{app.t('course.dialogueHeading')}</h3>
  {#if mode === 'read'}
    <label class="dialogue-toggle"><input type="checkbox" bind:checked={showTranslation} /> {app.t('course.dialogueTranslation')}</label>
    <ol class="dialogue-lines">
      {#each lines as line}
        <li>
          <small class="muted">{who(line)}</small>
          <div class="dialogue-line">
            <span lang={app.targetLang}>{line.JA}</span>
            <AudioButton audio={line.Audio ?? ''} text={line.JA} />
          </div>
          {#if showTranslation && line.ZH}<small class="muted">{line.ZH}</small>{/if}
        </li>
      {/each}
    </ol>
    <div class="dialogue-actions">
      <button type="button" class="btn" onclick={startShadow}>{app.t('course.dialogueShadow')}</button>
      {#if drillable}<button type="button" class="btn" onclick={startNext}>{app.t('course.dialogueNext')}</button>{/if}
      {#if rolePlay}<button type="button" class="btn" disabled={app.pending} onclick={rolePlay}>{app.t('course.dialogueRolePlay')}</button>{/if}
    </div>
  {:else if mode === 'shadow'}
    {@const line = lines[at]}
    <p class="hint">{app.t('course.dialogueLineOf', { n: at + 1, total: lines.length })} · {who(line)}</p>
    {#key at}
      <Shadowing text={line.JA} audio={line.Audio ?? ''} bind:settled />
    {/key}
    {#if line.ZH}<p class="muted">{line.ZH}</p>{/if}
    <div class="dialogue-actions">
      <button type="button" class="btn" disabled={at === 0} onclick={() => { at--; settled = false; }}>{app.t('course.dialoguePrev')}</button>
      <!-- Recording is the main step of each line; moving on takes over once it is settled. -->
      {#if at + 1 < lines.length}
        <button type="button" class="btn" class:primary={settled} onclick={() => { at++; settled = false; }}>{app.t('course.dialogueNextLine')}</button>
      {:else}
        <button type="button" class="btn" class:primary={settled} onclick={close}>{app.t('course.dialogueDone')}</button>
      {/if}
    </div>
    <button type="button" class="btn ghost small" onclick={close}>{app.t('course.dialogueBack')}</button>
  {:else if question}
    {@const prompt = lines[question.prompt]}
    <p class="hint">{app.t('course.dialogueQuestionOf', { n: at + 1, total: questions.length })} · {who(prompt)}</p>
    <p>{app.t('course.dialogueAsk')}</p>
    <div class="dialogue-line">
      {#if showPrompt}<span lang={app.targetLang}>{prompt.JA}</span>{:else}<button type="button" class="btn ghost small" onclick={() => { showPrompt = true; }}>{app.t('course.dialogueShowLine')}</button>{/if}
      <AudioButton audio={prompt.Audio ?? ''} text={prompt.JA} />
    </div>
    <div class="opts" role="group" aria-label={app.t('course.dialogueChoices')}>
      {#each question.choices as choice, i}
        <button
          type="button"
          class="opt"
          lang={app.targetLang}
          class:good={picked !== null && i === question.answer}
          class:bad={picked === i && i !== question.answer}
          class:dim={picked !== null && i !== question.answer && i !== picked}
          disabled={picked !== null}
          onclick={() => pick(i)}>{choice}</button>
      {/each}
    </div>
    {#if picked !== null}
      <p class="notice" class:good={picked === question.answer} role="status">{picked === question.answer ? app.t('labels.ui.verdictCorrect') : app.t('labels.ui.verdictIncorrect')}</p>
      <button type="button" class="btn primary block" onclick={advance}>{at + 1 < questions.length ? app.t('course.dialogueNextQuestion') : app.t('course.dialogueResult')}</button>
    {/if}
    <button type="button" class="btn ghost small" onclick={close}>{app.t('course.dialogueBack')}</button>
  {:else}
    <p class="notice" class:good={correct === questions.length} role="status">{app.t('course.dialogueScore', { correct, total: questions.length })}</p>
    <div class="dialogue-actions">
      <button type="button" class="btn primary" onclick={startNext}>{app.t('course.dialogueAgain')}</button>
      <button type="button" class="btn" onclick={close}>{app.t('course.dialogueBack')}</button>
    </div>
  {/if}
</section>

<style>
  .dialogue { display: grid; gap: var(--space-2); margin-block: var(--space-3); }
  .dialogue h3, .dialogue p { margin: 0; }
  .dialogue-toggle { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-label); }
  .dialogue-lines { display: grid; gap: var(--space-2); margin: 0; padding: 0; list-style: none; }
  .dialogue-lines li { display: grid; gap: .1rem; }
  .dialogue-line { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: .4rem; overflow-wrap: anywhere; }
  .dialogue-line span { min-width: 0; flex: 1 1 11rem; font-size: var(--text-title); }
  .dialogue-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .dialogue-actions .btn { flex: 1 1 9rem; }
</style>
