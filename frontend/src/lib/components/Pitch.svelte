<script lang="ts">
  import { app } from '../controller.svelte';
  import { accentType, accents, contour, morae } from '../pitch';

  let { kana, pitch = null }: { kana: string; pitch?: number[] | null } = $props();

  const parts = $derived(morae(kana));
  const shown = $derived(accents(pitch, parts.length));
  // The first accent sits nearest the reading, so it goes last.
  const rows = $derived(shown.map((drop) => contour(parts, drop)).reverse());
  const label = $derived(shown.map((drop) => app.t(`pitch.${accentType(drop, parts.length)}`)).join(app.t('common.listSep')));
</script>

{#if shown.length}
  <span class="pitch" title={label}>
    {#each rows as row}
      <span class="contour" aria-hidden="true">{#each row as mora}<span class="mora" class:high={mora.high} class:step={mora.step}>{mora.text}</span>{/each}</span>
    {/each}
    <span class="reading">{kana}</span>
  </span>
{:else}{kana}{/if}
