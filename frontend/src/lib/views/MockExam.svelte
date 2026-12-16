<script lang="ts">
  import { app } from '../controller.svelte';
  import type { MockExamData, MockSection } from '../models';
  import { formatClock, splitBlank } from '../mock.ts';

  let { data }: { data: MockExamData } = $props();

  const LEVELS = ['n5', 'n4', 'n3', 'n2', 'n1'];
  const questions = $derived((data.Sections ?? []).flatMap((s) => s.Questions.map((q) => ({ ...q, section: s.Section as MockSection }))));
  // The answers stay on the server, so a choice is kept only on this page until hand-in.
  let choices = $state<string[]>([]);
  let index = $state(0);
  let startedAt = $state(0);
  let now = $state(Date.now());

  const current = $derived(questions[index]);
  const twoColumns = $derived(!!current && current.Options.every((option) => [...option].length <= 5));
  const seconds = $derived(startedAt ? (now - startedAt) / 1000 : 0);
  const overTime = $derived(seconds > data.Minutes * 60);
  const sentence = $derived(current ? splitBlank(current.Prompt) : null);

  $effect(() => {
    if (!startedAt) return;
    const stopGuard = app.guardMockExit();
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => {
      clearInterval(timer);
      stopGuard();
    };
  });

  function start(): void {
    choices = questions.map(() => '');
    index = 0;
    startedAt = Date.now();
    now = startedAt;
  }

  function pick(option: string): void {
    choices[index] = option;
    if (document.activeElement instanceof HTMLElement && document.activeElement.closest('.opts')) {
      document.activeElement.blur();
    }
    if (index < questions.length - 1) index += 1;
  }

  function handIn(): void {
    void app.submitMock(data.Token, choices, seconds);
  }

  function onKey(event: KeyboardEvent): void {
    if (!startedAt || !current || app.pending || event.ctrlKey || event.metaKey || event.altKey || event.isComposing) return;
    if (event.target instanceof HTMLElement && event.target.closest('input, textarea, select')) return;
    if (/^[1-4]$/.test(event.key)) {
      if (event.repeat) return;
      const option = current.Options[Number(event.key) - 1];
      if (option !== undefined) pick(option);
    } else if (event.key === 'ArrowLeft' && index > 0) {
      event.preventDefault();
      index -= 1;
    } else if (event.key === 'ArrowRight' && index < questions.length - 1) {
      event.preventDefault();
      index += 1;
    }
  }
</script>

<svelte:window onkeydown={onKey} />

<h2>{app.t('mock.title', { level: data.Set.toUpperCase() })}</h2>

{#if !startedAt}
  <section class="card">
    <label class="field">{app.t('mock.level')}
      <select value={data.Set} disabled={app.pending} onchange={(event) => app.go(`/ui/mock?set=${(event.currentTarget as HTMLSelectElement).value}`)}>
        {#each LEVELS as level}<option value={level}>{level.toUpperCase()}</option>{/each}
      </select>
    </label>
    {#if questions.length}
      <p>{app.t('mock.intro', { count: questions.length, sections: data.Sections?.length ?? 0, minutes: data.Minutes })}</p>
      <ul class="mock-parts">
        {#each data.Sections ?? [] as section}
          <li>{app.t(`mock.section.${section.Section}`)} · {section.Questions.length}</li>
        {/each}
      </ul>
      {#if data.Missing?.length}<p class="hint">{app.t('mock.missing')}</p>{/if}
      <p class="hint">{app.t('mock.disclaimer')}</p>
      <button class="btn primary block" disabled={app.pending} onclick={start}>{app.t('mock.start')}</button>
    {:else}
      <p class="notice bad" role="alert">{app.t('mock.empty')}</p>
    {/if}
  </section>
{:else if current}
  <div class="roundbar">
    <span class="bar" aria-hidden="true"><span style:width="{((index + 1) / questions.length) * 100}%"></span></span>
    <span class="count">{index + 1}/{questions.length}</span>
  </div>
  <p class="mock-meta">
    <span>{app.t(`mock.section.${current.section}`)}</span>
    <span class:over={overTime}>{app.t('mock.elapsed', { time: formatClock(seconds), minutes: data.Minutes })}</span>
  </p>
  <p class="hint">{app.t(`mock.ask.${current.section}`)}</p>

  <section class="prompt" class:sentence={!!sentence} class:kana={current.section === 'orthography'} lang="ja" aria-label={app.t('mock.progress', { n: index + 1, total: questions.length })}>
    {#if sentence}
      <p>{sentence.before}<span class="blank">　</span>{sentence.after}</p>
    {:else}
      {current.Prompt}
    {/if}
  </section>

  <div class="opts" class:two={twoColumns} role="group" aria-label={app.t('quiz.optionsAria')}>
    {#each current.Options as option, i}
      <button class="opt" class:on={choices[index] === option} aria-pressed={choices[index] === option} disabled={app.pending} onclick={() => pick(option)}>
        <kbd aria-hidden="true">{i + 1}</kbd><span lang="ja">{option}</span>
      </button>
    {/each}
  </div>

  <div class="mock-nav">
    <button class="btn" disabled={index === 0 || app.pending} onclick={() => (index -= 1)}>{app.t('mock.prev')}</button>
    {#if index < questions.length - 1}
      <button class="btn" disabled={app.pending} onclick={() => (index += 1)}>{app.t('mock.next')}</button>
    {/if}
  </div>
  <button class="btn primary block" disabled={app.pending} onclick={handIn}>{app.t('mock.finish')}</button>
{/if}
