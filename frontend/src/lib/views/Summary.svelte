<script lang="ts">
  import { app } from '../controller.svelte';
  import type { SummaryData } from '../models';

  let { data }: { data: SummaryData } = $props();

  const percent = $derived(data.Total ? Math.round((data.Correct / data.Total) * 100) : 0);
  const message = $derived(percent === 100 ? '全部答對，漂亮！' : percent >= 80 ? '很穩，繼續保持。' : percent >= 50 ? '可從下方選擇錯題，再練習一次。' : '剛開始都是這樣，多練幾次就熟了。');
</script>

<section class="summary">
  <h2>本回合結算</h2>
  <div class="score-ring" style:--p="{percent}">
    <div><strong>{data.Correct}</strong><span>/ {data.Total}</span></div>
  </div>
  <p class="center">{message}</p>
  <p class="hint">僅計入首次作答；錯題重試與音訊問題跳過不計分。</p>

  {#if data.Missed.length}
    <h3 class="section-title">再練習一次</h3>
    <div class="list">
      {#each data.Missed as miss}
        <button class="row-btn" disabled={app.pending} onclick={() => app.start(miss.RetryHref)}>
          <span lang="ja">{miss.Label}</span><span aria-hidden="true">→</span>
        </button>
      {/each}
    </div>
  {/if}

  <div class="dock inline">
    <button class="btn primary block" disabled={app.pending} onclick={() => app.start(data.AgainHref)}>再來一回合</button>
    <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/home')}>回首頁</button>
  </div>
</section>
