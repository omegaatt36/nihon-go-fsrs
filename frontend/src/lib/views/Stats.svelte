<script lang="ts">
  import { app } from '../controller.svelte';
  import { localizedWeekday } from '../i18n';
  import { milestoneLabel } from '../milestones';
  import type { StatsData } from '../models';

  let { data }: { data: StatsData } = $props();

  // The server lists bands from weakest to strongest recall, so index maps straight to a colour.
  const total = (bands: { Count: number }[]) => bands.reduce((sum, band) => sum + band.Count, 0);
  const date = (value: string) => new Date(value).toLocaleDateString(app.locale);
  const milestones = $derived(data.Milestones);
  // A week's Monday is a calendar date, so it is read as one rather than as UTC midnight.
  const weekDate = (start: string) => {
    const [year, month, day] = start.split('-').map(Number);
    return new Date(year, month - 1, day).toLocaleDateString(app.locale, { month: 'numeric', day: 'numeric' });
  };
</script>

<h2>{app.t('stats.title')}</h2>
{#if data.Sections.some(section => total(section.Bands) > 0)}
  <p class="hint">{app.t('stats.metricsHint')}</p>
{/if}

{#if milestones}
  <section class="card milestones" aria-labelledby="milestones-title">
    <h3 id="milestones-title">{app.t('stats.milestones.title')}</h3>
    {#if milestones.Next}
      <p>{app.t('stats.milestones.next', { next: milestones.Next, words: milestones.Words })}</p>
      <div class="bar" role="progressbar" aria-label={app.t('stats.milestones.next', { next: milestones.Next, words: milestones.Words })} aria-valuemin="0" aria-valuemax={milestones.Next} aria-valuenow={milestones.Words}>
        <span style:width="{Math.round((milestones.Words / milestones.Next) * 100)}%"></span>
      </div>
    {/if}
    {#if milestones.Reached.length}
      <ul class="milestone-list">
        {#each milestones.Reached as milestone}
          <li><span>{milestoneLabel(milestone, app.locale)}</span><span class="muted">{milestone.ReachedAt ? date(milestone.ReachedAt) : app.t('stats.milestones.earlier')}</span></li>
        {/each}
      </ul>
    {:else}
      <p class="muted small">{app.t('stats.milestones.empty')}</p>
    {/if}
    <p class="hint">{app.t('stats.milestones.hint')}</p>
  </section>
{/if}

{#if data.Weeks?.length}
  <section class="card weeks" aria-labelledby="weeks-title">
    <h3 id="weeks-title">{app.t('stats.weeks.title')}</h3>
    <ul class="week-list">
      {#each data.Weeks as week, index}
        <li>
          <strong>{index === 0 ? app.t('stats.weeks.thisWeek') : app.t('stats.weeks.of', { date: weekDate(week.Start) })}</strong>
          <span class="muted">{week.Days ? app.t('stats.weeks.row', { days: week.Days, met: week.Met, learned: week.Learned }) : app.t('stats.weeks.none')}</span>
        </li>
      {/each}
    </ul>
    <p class="hint">{app.t('stats.weeks.hint')}</p>
  </section>
{/if}

{#each data.Sections as section}
  {@const sum = total(section.Bands)}
  <section class="card">
    <h3>{section.Kind ? app.kindTitle(section.Kind) : section.Title}</h3>
    {#if sum === 0}
      <p class="muted small">{app.t('stats.empty')}</p>
    {:else}
      <p class="hint">{app.t('stats.bandTitle')}</p>
      <div class="stack" role="img" aria-label={app.t('stats.bandTitle')}>
        {#each section.Bands as band, index}
          {#if band.Count > 0}<span style:flex-grow={band.Count} style:background="var(--band-{index})" title="{band.Label}: {band.Count}"></span>{/if}
        {/each}
      </div>
      <ul class="legend">
        {#each section.Bands as band, index}
          <li><i style:background="var(--band-{index})"></i>{band.Label}<strong>{band.Count}</strong></li>
        {/each}
      </ul>
      <p class="hint">{app.t('stats.metrics', { due: section.DueNow, accuracy: section.AccuracyPct, last7: section.Last7Days })}</p>
    {/if}
  </section>
{/each}

{#if data.Recall}
  <section class="card">
    <h3>{app.t('stats.recallTitle')}</h3>
    <div class="recall">
      <div><strong>{data.Recall.NextDay.Correct}<small> / {data.Recall.NextDay.Total}</small></strong><span>{app.t('stats.recall1d')}</span></div>
      <div><strong>{data.Recall.ThreeDays.Correct}<small> / {data.Recall.ThreeDays.Total}</small></strong><span>{app.t('stats.recall3d')}</span></div>
    </div>
    <p class="hint">{app.t('stats.recallHint')}</p>
    <h4>{app.t('stats.unaidedTitle')}</h4>
    {#if data.Recall.UnaidedNextDay.Total || data.Recall.UnaidedThreeDays.Total}
      <div class="recall">
        <div><strong>{data.Recall.UnaidedNextDay.Correct}<small> / {data.Recall.UnaidedNextDay.Total}</small></strong><span>{app.t('stats.recall1d')}</span></div>
        <div><strong>{data.Recall.UnaidedThreeDays.Correct}<small> / {data.Recall.UnaidedThreeDays.Total}</small></strong><span>{app.t('stats.recall3d')}</span></div>
      </div>
    {/if}
    <p class="hint">{app.t('stats.unaidedHint')}</p>
  </section>
  {@const kept = data.Recall.Retention}
  {@const pct = kept.Total ? Math.round((kept.Correct / kept.Total) * 100) : 0}
  <section class="card">
    <h3>{app.t('stats.retentionTitle')}</h3>
    {#if kept.Total}
      <p class="hero-count"><strong>{pct}%</strong> <small class="muted">{app.t('stats.retentionCount', { correct: kept.Correct, total: kept.Total })}</small></p>
    {/if}
    <p class="hint">{kept.Total < 20 ? app.t('stats.retentionFew', { target: data.TargetRetentionPct }) : pct < data.TargetRetentionPct - 5 ? app.t('stats.retentionLow', { target: data.TargetRetentionPct }) : app.t('stats.retentionOnTarget', { target: data.TargetRetentionPct })}</p>
  </section>
{/if}

{#if data.Daily?.length}
  <section class="card">
    <h3>{app.t('stats.dailyTitle')}</h3>
    <div class="forecast">
      {#each data.Daily as day}
        <div class="day">
          <span class="n">{day.Total}</span>
          <span class="col"><span style:height="{Math.max(day.Total ? 4 : 0, day.WidthPct)}%"></span></span>
          <span class="d">{day.DateLabel}</span>
          <span class="w">{localizedWeekday(day.Date, app.locale, day.Weekday)}</span>
        </div>
      {/each}
    </div>
    <p class="hint center">{app.t('stats.dailySummary', { total: data.DailyTotal, pct: data.DailyAccuracyPct })}</p>
  </section>
{/if}

{#if data.Forecast?.length}
  <section class="card">
    <h3>{app.t('stats.forecastTitle')}</h3>
    <div class="forecast">
      {#each data.Forecast as day}
        <div class="day">
          <span class="n">{day.DueCount}</span>
          <span class="col"><span style:height="{Math.max(day.DueCount ? 4 : 0, day.WidthPct)}%"></span></span>
          <span class="d">{day.DateLabel}</span>
          <span class="w">{localizedWeekday(day.Date, app.locale, day.Weekday)}</span>
        </div>
      {/each}
    </div>
    <p class="hint center">{app.t('stats.forecastSummary', { total: data.Forecast30Days })}</p>
  </section>
{/if}

<style>
  .milestone-list { display: grid; gap: var(--space-1); margin: var(--space-3) 0 0; padding: 0; list-style: none; }
  .week-list { display: grid; gap: var(--space-2); margin: var(--space-2) 0 0; padding: 0; list-style: none; }
  .week-list li { display: flex; flex-wrap: wrap; justify-content: space-between; gap: var(--space-1) var(--space-2); overflow-wrap: anywhere; }
  .milestone-list li { display: flex; flex-wrap: wrap; justify-content: space-between; gap: var(--space-1) var(--space-2); overflow-wrap: anywhere; }
</style>
