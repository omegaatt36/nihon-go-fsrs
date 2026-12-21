<script lang="ts">
  import { onDestroy } from 'svelte';
  import AudioButton from './AudioButton.svelte';
  import Icon from './Icon.svelte';
  import { api, userMessage } from '../api';
  import { app } from '../controller.svelte';
  import type { WordMnemonic } from '../models';

  // The word's memory aid; `allowed` lets the learner ask the AI for a new one.
  let { itemKey, allowed, saved }: { itemKey: string; allowed: boolean; saved: WordMnemonic | null } = $props();
  let fresh = $state<WordMnemonic | null>(null);
  let loading = $state(false);
  let error = $state('');
  let disposed = false;
  const aid = $derived(fresh ?? saved);
  onDestroy(() => { disposed = true; });

  async function ask(): Promise<void> {
    if (loading) return;
    loading = true;
    error = '';
    try {
      const response = await api('/ui/api/mnemonic', new URLSearchParams({ key: itemKey }));
      if (disposed) return;
      if (response.view !== 'word_mnemonic') throw new Error('unexpected mnemonic');
      fresh = response.data;
    } catch (err) {
      if (!disposed) error = userMessage(err, app.locale);
    } finally {
      if (!disposed) loading = false;
    }
  }
</script>

{#if aid || allowed}
  <section class="mnemonic" aria-live="polite">
    <h3 class="section-title">{app.t('mnemonic.title')}</h3>
    {#if aid}
      <p class="mnemonic-tip">{aid.Tip}</p>
      {#each aid.Examples ?? [] as example}
        <div class="mnemonic-example">
          <p lang={app.targetLang}>{example.Japanese} <AudioButton text={example.Japanese} /></p>
          {#if example.Reading}<p class="hint" lang={app.targetLang}>{example.Reading}</p>{/if}
          {#if example.Meaning}<p class="hint">{example.Meaning}</p>{/if}
        </div>
      {/each}
      <p class="hint">{app.t('mnemonic.disclaimer')}</p>
    {:else}
      <p class="hint">{app.t('mnemonic.intro')}</p>
    {/if}
    {#if allowed}
      <button type="button" class="btn block" disabled={loading} onclick={ask}><Icon name="idea" />{loading ? app.t('mnemonic.loading') : aid ? app.t('mnemonic.again') : app.t('mnemonic.button')}</button>
    {/if}
    {#if error}<p class="notice bad" role="alert">{error}</p>{/if}
  </section>
{/if}
