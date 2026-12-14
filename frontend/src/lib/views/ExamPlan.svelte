<script lang="ts">
  import { app } from '../controller.svelte';
  import type { ExamPlanData } from '../models';

  let { data }: { data: ExamPlanData } = $props();

  const LEVELS = ['n5', 'n4', 'n3', 'n2', 'n1'];
</script>

<h2>{app.t('examPlan.title')}</h2>

<form class="card" onsubmit={(event) => app.submitForm(event, '/ui/exam-plan', 'GET')}>
  <label class="field">{app.t('examPlan.targetLevel')}
    <select name="set" value={data.Set || 'n5'}>{#each LEVELS as level}<option value={level}>{level.toUpperCase()}</option>{/each}</select>
  </label>
  <label class="field">{app.t('examPlan.date')}<input type="date" name="date" value={data.Date} required /></label>
  <label class="field">{app.t('examPlan.minutes')}<input type="number" inputmode="numeric" name="minutes" min="1" max="1440" value={data.Minutes || 20} required /></label>
  <button class="btn primary block" disabled={app.pending}>{app.t('examPlan.calculate')}</button>
</form>

{#if data.Error}<p class="notice bad" role="alert">{data.Error}</p>{/if}

{#if data.Calculated}
  <section class="card">
    <p class="verdict-line" class:good={data.Fits} class:bad={!data.Fits}>{data.Fits ? app.t('examPlan.fits') : app.t('examPlan.notFits')}</p>
    <dl class="facts">
      <div><dt>{app.t('examPlan.daysLabel')}</dt><dd>{app.t('examPlan.daysUnit', { count: data.Days })}</dd></div>
      <div><dt>{app.t('examPlan.studyDaysLabel')}</dt><dd>{app.t('examPlan.daysUnit', { count: data.StudyDays })}</dd></div>
      <div><dt>{app.t('examPlan.totalLabel')}</dt><dd>{app.t('examPlan.wordsUnit', { count: data.Total })}</dd></div>
      <div><dt>{app.t('examPlan.learnedLabel')}</dt><dd>{app.t('examPlan.wordsUnit', { count: data.Learned })}</dd></div>
      <div><dt>{app.t('examPlan.remainingLabel')}</dt><dd>{app.t('examPlan.wordsUnit', { count: data.Remaining })}</dd></div>
      <div><dt>{app.t('examPlan.neededLabel')}</dt><dd>{app.t('examPlan.wordsApprox', { count: data.NeededPerDay })}</dd></div>
      <div><dt>{app.t('examPlan.capacityLabel')}</dt><dd>{app.t('examPlan.wordsApprox', { count: data.Capacity })}</dd></div>
    </dl>
    <details>
      <summary>{app.t('examPlan.assumptionsSummary')}</summary>
      <p class="hint">{app.t('examPlan.assumptionsDetails')}</p>
    </details>
  </section>
{/if}
