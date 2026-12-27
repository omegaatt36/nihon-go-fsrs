<script lang="ts">
  import { app } from '../controller.svelte';
  import type { OnyomiTally } from '../models';

  // How often the learner guesses a kanji they had not studied, before and after being shown the rule.
  let { tally }: { tally: OnyomiTally } = $props();
</script>

{#if tally.Before + tally.After}
  <dl class="tally">
    {#if tally.Before}<dt>{app.t('onyomi.tally.before')}</dt><dd>{app.t('onyomi.tally.count', { right: tally.BeforeRight, total: tally.Before })}</dd>{/if}
    {#if tally.After}<dt>{app.t('onyomi.tally.after')}</dt><dd>{app.t('onyomi.tally.count', { right: tally.AfterRight, total: tally.After })}</dd>{/if}
  </dl>
{/if}

<style>
  .tally { display: grid; grid-template-columns: 1fr auto; gap: var(--space-1) var(--space-3); margin: var(--space-3) 0 0; padding-top: var(--space-2); border-top: 1px solid var(--line); font-size: var(--text-label); }
  .tally dt { color: var(--ink-2); }
  .tally dd { margin: 0; font-weight: 600; }
</style>
