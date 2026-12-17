<script lang="ts">
  import { onDestroy } from 'svelte';
  import Icon from './Icon.svelte';
  import { api, userMessage } from '../api';
  import { app } from '../controller.svelte';

  // Asks the AI why a missed answer was wrong; `ticket` is the server's seal on the graded result.
  let { ticket }: { ticket: string } = $props();
  let loading = $state(false);
  let answer = $state('');
  let error = $state('');
  let disposed = false;
  onDestroy(() => { disposed = true; });

  async function explain(): Promise<void> {
    if (loading || answer) return;
    loading = true;
    error = '';
    try {
      const response = await api('/ui/api/explain', new URLSearchParams({ ticket }));
      if (disposed) return;
      if (response.view !== 'explain_answer') throw new Error('unexpected explain answer');
      answer = response.data.Answer;
    } catch (err) {
      if (!disposed) error = userMessage(err, app.locale);
    } finally {
      if (!disposed) loading = false;
    }
  }
</script>

<section class="explain" aria-live="polite">
  {#if answer}
    <p class="explain-title">{app.t('explain.title')}</p>
    <p class="explain-answer">{answer}</p>
    <p class="hint">{app.t('explain.disclaimer')}</p>
  {:else}
    <button type="button" class="btn block" disabled={loading} onclick={explain}><Icon name="help" />{loading ? app.t('explain.loading') : app.t('explain.button')}</button>
  {/if}
  {#if error}<p class="notice bad" role="alert">{error}</p>{/if}
</section>
