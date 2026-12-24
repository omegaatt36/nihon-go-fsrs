<script lang="ts">
  import { api, userMessage } from '../api';
  import AudioButton from '../components/AudioButton.svelte';
  import Icon from '../components/Icon.svelte';
  import { app } from '../controller.svelte';
  import { localizedReviewLabel } from '../i18n';
  import type { MessageKey } from '../i18n';
  import type { RecurringMistake, RestingCard, ReviewCorrection, ReviewData } from '../models';

  let { data }: { data: ReviewData } = $props();

  let removed = $state.raw<ReviewCorrection[]>([]);
  let removing = $state(0);
  let error = $state('');
  const corrections = $derived((data.Corrections ?? []).filter((c) => !removed.includes(c)));
  let added = $state(false);
  let answering = $state(false);
  const suggestions = $derived(data.Suggestions ?? []);
  const recurring = $derived(data.Recurring ?? []);
  function recurringTitle(r: RecurringMistake): string {
    if (r.Pattern === 'particle') return app.t('review.recurring.particle.title', { pair: r.Detail ?? '' });
    if (r.Pattern === 'form') {
      const forms = r.Kind === 'verb' ? app.labels.vbform : app.labels.adjform;
      return app.t('review.recurring.form.title', { kind: app.kindTitle(r.Kind), form: forms?.[r.Detail ?? ''] ?? r.Detail ?? '' });
    }
    return app.t(`review.recurring.${r.Pattern}.title` as MessageKey);
  }
  const resting = $derived(data.Resting ?? []);
  let woken = $state(false);
  // Two cards of one word differ only in what they ask.
  function restingKind(card: RestingCard): string {
    const { labels } = app;
    const how = { vocab: labels.vdir, kanji: labels.kdir, adjective: labels.adjform, verb: labels.vbform }[card.Kind as string]?.[card.Direction];
    return how ? `${app.kindTitle(card.Kind)} · ${how}` : app.kindTitle(card.Kind);
  }
  function backOn(day: string): string {
    const [year = 0, month = 1, date = 1] = day.split('-').map(Number);
    return new Date(year, month - 1, date).toLocaleDateString(app.locale, { month: 'numeric', day: 'numeric' });
  }
  const active = $derived(data.Sections.filter((section) => (section.Entries?.length ?? 0) > 0));
  const empty = $derived(data.Sections.filter((section) => (section.Entries?.length ?? 0) === 0));
  const sectionTitle = (section: ReviewData['Sections'][number]) =>
    section.Kind ? app.kindTitle(section.Kind) : section.Title;

  // Removing takes the sentence out of the drill; its progress stays, so
  // saving it again picks up where it left off.
  async function remove(correction: ReviewCorrection): Promise<void> {
    if (removing || answering) return;
    removing = correction.ID;
    added = false;
    error = '';
    try {
      const response = await api('/ui/api/corrections/delete', new URLSearchParams({ id: String(correction.ID) }));
      if (response.view !== 'correction') throw new Error('unexpected correction reply');
      removed = [...removed, correction];
    } catch (err) {
      error = userMessage(err, app.locale);
    } finally {
      removing = 0;
    }
  }

  // Adding is the learner's confirmation: an assistant can only suggest, and
  // the sentence reaches the drill only from here.
  async function answer(id: number, add: boolean): Promise<void> {
    if (answering || removing) return;
    answering = true;
    added = false;
    error = '';
    try {
      added = await app.answerSuggestion(id, add) && add;
    } finally {
      answering = false;
    }
  }
</script>

{#snippet said(text: string)}
  <p class="small review-said"><span class="muted">{app.t('review.correction.saidLabel')}</span> <span class="bad-text"><span aria-hidden="true">✗ </span><span lang={app.targetLang}>{text}</span></span></p>
{/snippet}

<h2>{app.t('review.title')}</h2>
<p class="muted center small">{app.t('review.subtitle')}</p>

{#if error}<p class="notice bad" role="alert">{error}</p>{/if}
{#if added}<p class="notice good" role="status">{app.t('review.suggestion.added')}</p>{/if}

{#if woken}<p class="notice good" role="status">{app.t('review.resting.ended')}</p>{/if}

{#if suggestions.length > 0}
  <section class="card">
    <h3>{app.t('review.suggestions')}</h3>
    <p class="hint small">{app.t('review.suggestions.hint')}</p>
    <ul class="review-corrections">
      {#each suggestions as s (s.ID)}
        <li>
          <p class="muted small">{app.t('review.suggestion.from', { source: s.Source })}</p>
          {#if s.Said}{@render said(s.Said)}{/if}
          <p class="review-correction-ja" lang={app.targetLang}>{s.JA} <AudioButton text={s.JA} /></p>
          <p class="small">{s.ZH}</p>
          {#if s.Note}<p class="hint small">{s.Note}</p>{/if}
          <div class="review-correction-actions">
            <button class="btn" disabled={app.pending || answering || !!removing} onclick={() => answer(s.ID, true)}>{app.t('review.suggestion.add')}</button>
            <button class="btn ghost" disabled={app.pending || answering || !!removing} onclick={() => answer(s.ID, false)}>{app.t('review.suggestion.dismiss')}</button>
          </div>
        </li>
      {/each}
    </ul>
  </section>
{/if}

{#if resting.length > 0}
  <section class="card">
    <h3>{app.t('review.resting')}</h3>
    <p class="hint small">{app.t('review.resting.hint')}</p>
    <ul class="review-corrections">
      {#each resting as card (JSON.stringify([card.Kind, card.Direction, card.Key]))}
        <li>
          <p class="review-correction-ja" lang={app.targetLang}>{localizedReviewLabel(card.Label, app.locale)}</p>
          <p class="muted small">{restingKind(card)} · {app.t('review.resting.back', { date: backOn(card.BackOn), count: card.Wrong })}</p>
          <div class="review-correction-actions">
            <button class="btn" disabled={app.pending || answering || !!removing} onclick={async () => { woken = await app.endRest(card); }}>{app.t('review.resting.end')}</button>
          </div>
        </li>
      {/each}
    </ul>
  </section>
{/if}

{#if active.length === 0 && corrections.length === 0 && !added && suggestions.length === 0}
  <section class="card center review-none">
    <p class="muted">{app.t('review.empty')}</p>
    <button class="btn primary block" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('review.goPractice')}</button>
  </section>
{:else}
  {#if data.PracticeHref && data.PracticeCount}
    <button class="btn primary block" disabled={app.pending} onclick={() => app.startMistakes()}>{app.t('review.practice', { count: data.PracticeCount })}</button>
  {/if}
  {#if recurring.length > 0}
    <section class="card">
      <h3>{app.t('review.recurring.heading')}</h3>
      <ul class="review-corrections">
        {#each recurring as r}
          <li>
            <p class="review-recurring-title"><strong>{recurringTitle(r)}</strong> <small class="muted">{app.t('review.recurring.count', { count: r.Count })}</small></p>
            <p class="hint small">{app.t(`review.recurring.${r.Pattern}.tip` as MessageKey)}</p>
            {#each r.Items as item}
              <button class="row-btn" disabled={app.pending} onclick={() => app.start(item.RetryHref)}>
                <span class="row-main">
                  <span lang={app.targetLang}>{localizedReviewLabel(item.Label, app.locale)}</span>
                  <small class="muted"><span lang={app.targetLang}><s>{item.Picked}</s> → {item.Expected}</span></small>
                </span>
                <Icon name="next" />
              </button>
            {/each}
          </li>
        {/each}
      </ul>
    </section>
  {/if}
  {#if corrections.length > 0}
    <section class="card">
      <h3>{app.t('review.corrections')}</h3>
      <ul class="review-corrections">
        {#each corrections as c (c.ID)}
          <li>
            {@render said(c.Said)}
            <p class="review-correction-ja" lang={app.targetLang}>{c.JA} <AudioButton text={c.JA} /></p>
            <p class="small">{c.ZH}</p>
            {#if c.Note}<p class="hint small">{c.Note}</p>{/if}
            <div class="review-correction-actions">
              <button class="btn" disabled={app.pending} onclick={() => app.start(c.RetryHref)}>{app.t('review.correction.practice')}</button>
              <button class="btn ghost" disabled={app.pending || answering || !!removing} onclick={() => remove(c)}>{app.t('review.correction.remove')}</button>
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
  .review-recurring-title { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-2); }
  .review-correction-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-top: var(--space-1); }
</style>
