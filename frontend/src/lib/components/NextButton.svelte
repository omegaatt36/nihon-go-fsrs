<script lang="ts">
  import Icon from './Icon.svelte';
  import { autoNext } from '../auto-next.ts';
  import { app } from '../controller.svelte';

  let { label, auto, ms }: { label: string; auto: boolean; ms: number } = $props();

  let paused = $state(false);
  let button: HTMLButtonElement;

  $effect(() => {
    if (!auto || paused || app.pending) return;
    return autoNext(ms, () => { paused = true; void app.next(); }, window);
  });

  // Focus lets Enter and Space activate the button natively, without a global key
  // handler. It waits for `pending` to clear: a disabled button cannot take focus.
  $effect(() => {
    if (!app.pending) button.focus({ preventScroll: true });
  });
</script>

<svelte:window onpointerdown={() => (paused = true)} onkeydown={() => (paused = true)} onwheel={() => (paused = true)} onscroll={() => (paused = true)} />

{#if auto}
  <div class="advance-status" role="status">
    {#if paused}<span>{app.t('next.autoPaused')}</span>
    {:else}<span>{app.t('next.autoUpcoming')}</span><button class="btn ghost" onclick={() => (paused = true)}>{app.t('next.pause')}</button>{/if}
  </div>
{/if}

<button bind:this={button} class="btn primary block next" disabled={app.pending} onclick={() => app.next()}>
  {#if auto && !paused}<span class="fill" style:animation-duration="{ms}ms"></span>{/if}
  <span class="label">{label}<Icon name="next" /></span>
</button>
