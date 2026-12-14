<script lang="ts">
  import type { StatsData } from '../models';

  let { data }: { data: StatsData } = $props();

  // The server lists bands from weakest to strongest recall, so index maps straight to a colour.
  const total = (bands: { Count: number }[]) => bands.reduce((sum, band) => sum + band.Count, 0);
</script>

<h2>學習統計</h2>

{#each data.Sections as section}
  {@const sum = total(section.Bands)}
  <section class="card">
    <h3>{section.Title}</h3>
    {#if sum === 0}
      <p class="muted small">還沒有練習紀錄。</p>
    {:else}
      <div class="stack" role="img" aria-label="記憶率分佈">
        {#each section.Bands as band, index}
          {#if band.Count > 0}<span style:flex-grow={band.Count} style:background="var(--band-{index})" title="{band.Label}：{band.Count}"></span>{/if}
        {/each}
      </div>
      <ul class="legend">
        {#each section.Bands as band, index}
          <li><i style:background="var(--band-{index})"></i>{band.Label}<strong>{band.Count}</strong></li>
        {/each}
      </ul>
      <p class="hint">今日待複習 {section.DueNow} · 正確率 {section.AccuracyPct}% · 近 7 天 {section.Last7Days} 題</p>
    {/if}
  </section>
{/each}

{#if data.Recall}
  <section class="card">
    <h3>記憶檢驗（近 7 天）</h3>
    <div class="recall">
      <div><strong>{data.Recall.NextDay.Correct}<small> / {data.Recall.NextDay.Total}</small></strong><span>隔 1 天後答對</span></div>
      <div><strong>{data.Recall.ThreeDays.Correct}<small> / {data.Recall.ThreeDays.Total}</small></strong><span>隔 3 天以上答對</span></div>
    </div>
    <p class="hint">同一題在各期間只計入第一次作答；開始記錄前的作答不計入。</p>
  </section>
{/if}

{#if data.Daily?.length}
  <section class="card">
    <h3>近 7 天作答</h3>
    <div class="forecast">
      {#each data.Daily as day}
        <div class="day">
          <span class="n">{day.Total}</span>
          <span class="col"><span style:height="{Math.max(day.Total ? 4 : 0, day.WidthPct)}%"></span></span>
          <span class="d">{day.DateLabel}</span>
          <span class="w">{day.Weekday}</span>
        </div>
      {/each}
    </div>
    <p class="hint center">共 {data.DailyTotal} 題 · 正確率 {data.DailyAccuracyPct}%</p>
  </section>
{/if}

{#if data.Forecast?.length}
  <section class="card">
    <h3>複習預測</h3>
    <div class="forecast">
      {#each data.Forecast as day}
        <div class="day">
          <span class="n">{day.DueCount}</span>
          <span class="col"><span style:height="{Math.max(day.DueCount ? 4 : 0, day.WidthPct)}%"></span></span>
          <span class="d">{day.DateLabel}</span>
          <span class="w">{day.Weekday}</span>
        </div>
      {/each}
    </div>
    <p class="hint center">未來 30 天預計共 {data.Forecast30Days} 題</p>
  </section>
{/if}
