<script lang="ts">
  import { app } from '../controller.svelte';
  import type { Question } from '../models';
  import { answerScript, romajiToKana } from '../romaji';

  let { q }: { q: Question } = $props();

  let picked = $state('');
  let input: HTMLInputElement;

  // Pure-kana answers are typed as romaji and previewed as kana; anything else is typed as is.
  const script = $derived(answerScript(q.Answer));
  const preview = $derived(script ? romajiToKana(picked, script, app.kana) : picked);
  const placeholder = $derived(script ? '用羅馬拼音輸入' : /^[A-Za-z' -]+$/.test(q.Answer) ? '輸入羅馬拼音' : '輸入答案');

  $effect(() => input.focus({ preventScroll: true }));

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    if (preview.trim()) void app.answer(preview.trim());
  }
</script>

<form class="typed" onsubmit={submit}>
  <input
    bind:this={input}
    bind:value={picked}
    {placeholder}
    aria-label="輸入答案"
    autocomplete="off"
    autocapitalize="off"
    autocorrect="off"
    spellcheck="false"
    readonly={app.pending || app.answerToRetry !== null}
    oncompositionstart={() => (app.composing = true)}
    oncompositionend={() => (app.composing = false)}
  />
  <p class="preview" lang="ja" aria-live="polite">{script && preview !== picked ? preview : ' '}</p>
  <button class="btn primary block" disabled={app.pending || app.answerToRetry !== null || !preview.trim()}>送出</button>
  <button type="button" class="btn ghost block" disabled={app.pending || app.answerToRetry !== null} onclick={() => app.answer('')}>我不知道</button>
</form>
