<script lang="ts">
  import type { Segment } from '../models';

  let { segments }: { segments: Segment[] } = $props();
</script>

{#each segments as segment}{#if segment.Reading}<ruby>{segment.Text}<rt>{segment.Reading}</rt></ruby>{:else}{segment.Text}{/if}{/each}
