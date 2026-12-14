<script lang="ts">
  import { app } from '../controller.svelte';
  import type { ReviewData } from '../models';

  let { data }: { data: ReviewData } = $props();
</script>

<h2>弱點練習</h2>
<p class="muted center small">錯最多的項目，點一下立刻針對練習。</p>

{#each data.Sections as section}
  <section class="card">
    <h3>{section.Title}</h3>
    {#each section.Entries ?? [] as entry}
      <button class="row-btn" disabled={app.pending} onclick={() => app.start(entry.RetryHref)}>
        <span lang="ja">{entry.Label}</span>
        <small class="muted"><b class="bad-text">錯 {entry.Wrong}</b> · 對 {entry.Correct} →</small>
      </button>
    {:else}
      <p class="muted small">尚無紀錄</p>
    {/each}
  </section>
{/each}
