<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import { app } from '../controller.svelte';
  import { localizedReviewLabel } from '../i18n';
  import type { ReviewData } from '../models';

  let { data }: { data: ReviewData } = $props();

  const active = $derived(data.Sections.filter((section) => (section.Entries?.length ?? 0) > 0));
  const empty = $derived(data.Sections.filter((section) => (section.Entries?.length ?? 0) === 0));
  const sectionTitle = (section: ReviewData['Sections'][number]) =>
    section.Kind ? app.kindTitle(section.Kind) : section.Title;
</script>

<h2>{app.t('review.title')}</h2>
<p class="muted center small">{app.t('review.subtitle')}</p>

{#if active.length === 0}
  <section class="card center review-none">
    <p class="muted">{app.t('review.empty')}</p>
    <button class="btn primary block" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('review.goPractice')}</button>
  </section>
{:else}
  {#each active as section}
    <section class="card">
      <h3>{sectionTitle(section)}</h3>
      {#each section.Entries ?? [] as entry}
        <button class="row-btn" disabled={app.pending} onclick={() => app.start(entry.RetryHref)}>
          <span class="row-main">
            <span lang="ja">{localizedReviewLabel(entry.Label, app.locale)}</span>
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
