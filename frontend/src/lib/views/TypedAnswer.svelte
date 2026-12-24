<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../controller.svelte';
  import type { Question } from '../models';
  import { answerScript, romajiToKana } from '../romaji';

  let { q }: { q: Question } = $props();

  let picked = $state('');
  let input: HTMLInputElement;
  let compact = $state(false);

  onMount(() => {
    const viewport = window.visualViewport;
    const resize = () => { compact = (viewport?.height ?? window.innerHeight) < 520; };
    resize();
    const target = viewport ?? window;
    target.addEventListener('resize', resize);
    return () => target.removeEventListener('resize', resize);
  });

  // Pure-kana answers are typed as romaji and previewed as kana; anything else is typed as is.
  const script = $derived(answerScript(q.Answer));
  const preview = $derived(script ? romajiToKana(picked, script, app.kana) : picked);
  const placeholder = $derived(script ? app.t('typed.placeholderKana') : app.targetLang === 'ja' && /^[A-Za-z' -]+$/.test(q.Answer) ? app.t('typed.placeholderRomaji') : app.t('typed.placeholderAnswer'));

  $effect(() => input.focus({ preventScroll: true }));

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    if (preview.trim()) void app.answer(preview.trim());
  }
</script>

<form class="typed" class:compact onsubmit={submit}>
  <input
    bind:this={input}
    bind:value={picked}
    {placeholder}
    aria-label={app.t('typed.inputAria')}
    enterkeyhint="done"
    autocomplete="off"
    autocapitalize="off"
    autocorrect="off"
    spellcheck="false"
    readonly={app.pending || app.answerToRetry !== null}
    oncompositionstart={() => (app.composing = true)}
    oncompositionend={() => (app.composing = false)}
  />
  <p class="preview" lang="ja" aria-live="polite">{script && preview !== picked ? preview : ' '}</p>
  <button class="btn primary block" disabled={app.pending || app.answerToRetry !== null || !preview.trim()}>{app.t('typed.submit')}</button>
  <button type="button" class="btn ghost block" disabled={app.pending || app.answerToRetry !== null} onclick={() => app.answer('')}>{app.t('quiz.dontKnow')}</button>
</form>
