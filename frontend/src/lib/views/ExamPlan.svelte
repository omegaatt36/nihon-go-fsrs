<script lang="ts">
  import { app } from '../controller.svelte';
  import type { ExamPlanData } from '../models';

  let { data }: { data: ExamPlanData } = $props();

  const LEVELS = ['n5', 'n4', 'n3', 'n2', 'n1'];
</script>

<h2>JLPT 考試計畫</h2>

<form class="card" onsubmit={(event) => app.submitForm(event, '/ui/exam-plan', 'GET')}>
  <label class="field">目標級別
    <select name="set" value={data.Set || 'n5'}>{#each LEVELS as level}<option value={level}>{level.toUpperCase()}</option>{/each}</select>
  </label>
  <label class="field">考試日期<input type="date" name="date" value={data.Date} required /></label>
  <label class="field">每天可用分鐘<input type="number" inputmode="numeric" name="minutes" min="1" max="1440" value={data.Minutes || 20} required /></label>
  <button class="btn primary block" disabled={app.pending}>估算計畫</button>
</form>

{#if data.Error}<p class="notice bad" role="alert">{data.Error}</p>{/if}

{#if data.Calculated}
  <section class="card">
    <p class="verdict-line" class:good={data.Fits} class:bad={!data.Fits}>{data.Fits ? '依此粗估可以完成' : '依此粗估時間不足；可增加時間或縮小範圍'}</p>
    <dl class="facts">
      <div><dt>距離考試</dt><dd>{data.Days} 天</dd></div>
      <div><dt>安排新字的天數</dt><dd>{data.StudyDays} 天</dd></div>
      <div><dt>本級單字</dt><dd>{data.Total} 字</dd></div>
      <div><dt>已達複習狀態</dt><dd>{data.Learned} 字</dd></div>
      <div><dt>尚未達複習狀態</dt><dd>{data.Remaining} 字</dd></div>
      <div><dt>平均每天需完成</dt><dd>約 {data.NeededPerDay} 字</dd></div>
      <div><dt>依設定時間可完成</dt><dd>約 {data.Capacity} 字</dd></div>
    </dl>
    <details>
      <summary>估算假設</summary>
      <p class="hint">有兩天以上時，最後約 20% 天數留作複習；每個尚未達複習狀態的字都以全新單字估算，假設學習及兩次複習共需 2 分鐘。此數量包含學習中的字與標記「已會」的字。僅計所選級別，未計其他級別、既有到期題、其他練習或個人速度；實際 FSRS 排程會不同。</p>
    </details>
  </section>
{/if}
