<script lang="ts">
  import { api, userMessage } from '../api';
  import Icon from '../components/Icon.svelte';
  import { app } from '../controller.svelte';
  import { localizedReviewLabel } from '../i18n';
  import type { ReviewData } from '../models';

  let { data }: { data: ReviewData } = $props();

  let removed = $state<number[]>([]);
  let removing = $state(0);
  let error = $state('');
  const corrections = $derived((data.Corrections ?? []).filter((c) => !removed.includes(c.ID)));
  // Suggestions the learner answered on this page: added ones stay listed,
  // marked as added; dismissed ones leave.
  let added = $state<number[]>([]);
  let dismissed = $state<number[]>([]);
  let answering = $state(0);
  const suggestions = $derived((data.Suggestions ?? []).filter((s) => !dismissed.includes(s.ID)));
  const active = $derived(data.Sections.filter((section) => (section.Entries?.length ?? 0) > 0));
  const empty = $derived(data.Sections.filter((section) => (section.Entries?.length ?? 0) === 0));
  const sectionTitle = (section: ReviewData['Sections'][number]) =>
    section.Kind ? app.kindTitle(section.Kind) : section.Title;

  // Removing takes the sentence out of the drill; its progress stays, so
  // saving it again picks up where it left off.
  async function remove(id: number): Promise<void> {
    if (removing) return;
    removing = id;
    error = '';
    try {
      const response = await api('/ui/api/corrections/delete', new URLSearchParams({ id: String(id) }));
      if (response.view !== 'correction') throw new Error('unexpected correction reply');
      removed = [...removed, id];
    } catch (err) {
      error = userMessage(err, app.locale);
    } finally {
      removing = 0;
    }
  }

  // Adding is the learner's confirmation: an assistant can only suggest, and
  // the sentence reaches the drill only from here.
  async function answer(id: number, add: boolean): Promise<void> {
    if (answering) return;
    answering = id;
    error = '';
    try {
      const response = await api(add ? '/ui/api/suggestions/add' : '/ui/api/suggestions/dismiss', new URLSearchParams({ id: String(id) }));
      if (response.view !== 'suggestion') throw new Error('unexpected suggestion reply');
      if (add) added = [...added, id];
      else dismissed = [...dismissed, id];
    } catch (err) {
      error = userMessage(err, app.locale);
    } finally {
      answering = 0;
    }
  }
</script>

{#snippet said(text: string)}
  <p class="small review-said"><span class="muted">{app.t('review.correction.saidLabel')}</span> <span class="bad-text"><span aria-hidden="true">✗ </span><span lang={app.targetLang}>{text}</span></span></p>
{/snippet}

<h2>{app.t('review.title')}</h2>
<p class="muted center small">{app.t('review.subtitle')}</p>

{#if suggestions.length > 0}
  <section class="card">
    <h3>{app.t('review.suggestions')}</h3>
    <p class="hint small">{app.t('review.suggestions.hint')}</p>
    <ul class="review-corrections">
      {#each suggestions as s (s.ID)}
        <li>
          <p class="muted small">{app.t('review.suggestion.from', { source: s.Source })}</p>
          {#if s.Said}{@render said(s.Said)}{/if}
          <p class="review-correction-ja" lang={app.targetLang}>{s.JA}</p>
          <p class="small">{s.ZH}</p>
          {#if s.Note}<p class="hint small">{s.Note}</p>{/if}
          {#if added.includes(s.ID)}
            <p class="notice good" role="status">{app.t('review.suggestion.added')}</p>
          {:else}
            <div class="review-correction-actions">
              <button class="btn" disabled={app.pending || answering === s.ID} onclick={() => answer(s.ID, true)}>{app.t('review.suggestion.add')}</button>
              <button class="btn ghost" disabled={app.pending || answering === s.ID} onclick={() => answer(s.ID, false)}>{app.t('review.suggestion.dismiss')}</button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

{#if active.length === 0 && corrections.length === 0}
  <section class="card center review-none">
    <p class="muted">{app.t('review.empty')}</p>
    <button class="btn primary block" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('review.goPractice')}</button>
  </section>
{:else}
  {#if data.PracticeHref && data.PracticeCount}
    <button class="btn primary block" disabled={app.pending} onclick={() => app.startMistakes()}>{app.t('review.practice', { count: data.PracticeCount })}</button>
  {/if}
  {#if error}<p class="notice bad" role="alert">{error}</p>{/if}
  {#if corrections.length > 0}
    <section class="card">
      <h3>{app.t('review.corrections')}</h3>
      <ul class="review-corrections">
        {#each corrections as c (c.ID)}
          <li>
            {@render said(c.Said)}
            <p class="review-correction-ja" lang={app.targetLang}>{c.JA}</p>
            <p class="small">{c.ZH}</p>
            {#if c.Note}<p class="hint small">{c.Note}</p>{/if}
            <div class="review-correction-actions">
              <button class="btn" disabled={app.pending} onclick={() => app.start(c.RetryHref)}>{app.t('review.correction.practice')}</button>
              <button class="btn ghost" disabled={app.pending || removing === c.ID} onclick={() => remove(c.ID)}>{app.t('review.correction.remove')}</button>
            </div>
          </li>
        {/each}
      </ul>
    </section>
  {/if}
  {#each active as section}
    <section class="card">
      <h3>{sectionTitle(section)}</h3>
      {#each section.Entries ?? [] as entry}
        <button class="row-btn" disabled={app.pending} onclick={() => app.start(entry.RetryHref)}>
          <span class="row-main">
            <span lang={app.targetLang}>{localizedReviewLabel(entry.Label, app.locale)}</span>
            <small class="muted"><b class="bad-text">{app.t('review.wrongCount', { count: entry.Wrong })}</b> · {app.t('review.correctCount', { count: entry.Correct })}</small>
          </span>
          <Icon name="next" />
        </button>
        {#if entry.DetailHref}
          <button class="btn ghost review-detail" disabled={app.pending} onclick={() => app.go(entry.DetailHref ?? '')}>{data.MnemonicAvailable ? app.t('review.detailMnemonic') : app.t('review.detail')}</button>
        {/if}
      {/each}
    </section>
  {/each}
  {#if empty.length > 0}
    <details class="card review-empty">
      <summary>{app.t('review.emptySummary', { count: empty.length })}</summary>
      <ul class="review-empty-list">
        {#each empty as section}
          <li>{sectionTitle(section)}</li>
        {/each}
      </ul>
    </details>
  {/if}
{/if}

<style>
  .review-corrections { list-style: none; padding: 0; margin: 0; display: grid; gap: var(--space-3); }
  .review-corrections li { border-top: 1px solid var(--line); padding-top: var(--space-3); display: grid; gap: var(--space-1); }
  .review-corrections li:first-child { border-top: 0; padding-top: 0; }
  .review-corrections p { margin: 0; overflow-wrap: anywhere; }
  .review-correction-ja { font-size: var(--text-title); font-weight: 600; }
  .review-correction-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-top: var(--space-1); }
</style>
