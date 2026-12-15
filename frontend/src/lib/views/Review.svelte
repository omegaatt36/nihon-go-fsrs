<script lang="ts">
  import { app } from '../controller.svelte';
  import { localizedReviewLabel } from '../i18n';
  import type { ReviewData } from '../models';

  let { data }: { data: ReviewData } = $props();
</script>

<h2>{app.t('review.title')}</h2>
<p class="muted center small">{app.t('review.subtitle')}</p>

{#each data.Sections as section}
  <section class="card">
    <h3>{section.Kind ? app.kindTitle(section.Kind) : section.Title}</h3>
    {#each section.Entries ?? [] as entry}
      <button class="row-btn" disabled={app.pending} onclick={() => app.start(entry.RetryHref)}>
        <span lang="ja">{localizedReviewLabel(entry.Label, app.locale)}</span>
        <small class="muted"><b class="bad-text">{app.t('review.wrongCount', { count: entry.Wrong })}</b> · {app.t('review.correctCount', { count: entry.Correct })} →</small>
      </button>
      {#if entry.DetailHref}
        <button class="btn ghost review-detail" disabled={app.pending} onclick={() => app.go(entry.DetailHref ?? '')}>{data.MnemonicAvailable ? app.t('review.detailMnemonic') : app.t('review.detail')}</button>
      {/if}
    {:else}
      <p class="muted small">{app.t('review.empty')}</p>
    {/each}
  </section>
{/each}
