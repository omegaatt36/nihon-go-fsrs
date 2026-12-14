<script lang="ts">
  import { parseGloss } from '../gloss';

  // `inline` keeps every sense on one line, for option buttons and prompts.
  let { text, inline = false }: { text: string; inline?: boolean } = $props();
  const senses = $derived(parseGloss(text));
</script>

<span class="gloss" class:inline>
  {#each senses as sense}
    <span class="sense">{#if sense.tags}<span class="pos">{sense.tags}</span>{/if}{sense.text}</span>
  {/each}
</span>
