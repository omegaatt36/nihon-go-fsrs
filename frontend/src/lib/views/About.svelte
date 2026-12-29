<script lang="ts">
  import { app } from '../controller.svelte';
  import type { AboutCredit, AboutData } from '../models';

  let { data }: { data: AboutData } = $props();
</script>

{#snippet credit(c: AboutCredit)}
  <li>{#if c.URL}<a href={c.URL} target="_blank" rel="noopener noreferrer">{c.Name}</a>{:else}{c.Name}{/if} · {c.License}</li>
{/snippet}

<h2>{app.t('about.title')}</h2>

{#if data.Words || data.PackFiles.length || data.Audio}
<section class="card">
  <h3>{app.t('about.content.title')}</h3>
  <p>{app.t('about.content.counts', { words: data.Words, kanji: data.Kanji })}</p>
  {#if data.Grammar}<p>{app.t('about.content.grammar', { points: data.Grammar })}</p>{/if}
  {#if data.PackFiles.length}
    <p>{app.t('about.pack.loaded')}</p>
    <ul>{#each data.PackFiles as file}<li><code>{file}</code></li>{/each}</ul>
  {:else}
    <p>{app.t('about.pack.none')}</p>
  {/if}
  <p class="hint">{data.Audio ? app.t('about.audio.on') : app.t('about.audio.off')}</p>
  {#if data.AudioPackClips}<p>{app.t('about.audio.clips', { clips: data.AudioPackClips })}</p>{/if}
  {#if data.AudioPackFiles?.length}
    <p>{app.t('about.audio.loaded')}</p>
    <ul>{#each data.AudioPackFiles as file}<li><code>{file}</code></li>{/each}</ul>
  {/if}
</section>
{/if}

{#if data.PackAttribution}
  <section class="card">
    <h3>{app.t('about.pack.attribution')}</h3>
    <pre class="attribution">{data.PackAttribution}</pre>
  </section>
{:else if data.PackFiles.length}
  <p class="notice" role="status">{app.t('about.pack.noAttribution')}</p>
{/if}

{#if data.AudioPackAttribution}
  <section class="card">
    <h3>{app.t('about.audio.attribution')}</h3>
    <pre class="attribution">{data.AudioPackAttribution}</pre>
  </section>
{:else if data.AudioPackFiles?.length}
  <p class="notice" role="status">{app.t('about.audio.noAttribution')}</p>
{/if}

<section class="card">
  <h3>{app.t('about.credits.title')}</h3>
  <p>{app.t('about.credits.builtin')}</p>
  <ul>{#each data.Credits as c}{@render credit(c)}{/each}</ul>
  {#if data.Reading.length}
    <h3>{app.t('about.reading.title')}</h3>
    <ul>{#each data.Reading as c}{@render credit(c)}{/each}</ul>
  {/if}
</section>
