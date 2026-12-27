<script lang="ts">
  import { app } from '../controller.svelte';

  // How a kanji sounds to a learner who reads Chinese. Taiwan learns to read with Zhuyin, so it leads there.
  let { sound }: { sound: { Traditional?: string; Zhuyin: string; Pinyin: string; Taiwanese?: string } } = $props();
</script>

{#if sound.Traditional}<span>{app.t('onyomi.traditional', { form: sound.Traditional })}</span>{/if}
<span>{app.t('onyomi.mandarin')} {#if app.locale === 'zh-TW'}<strong>{sound.Zhuyin}</strong>{' '}{/if}<span lang="zh-Latn-pinyin">{sound.Pinyin}</span></span>
{#if sound.Taiwanese}<span>{app.t('onyomi.taiwanese')} <strong lang="nan-Latn">{sound.Taiwanese}</strong></span>{/if}

<style>
  span + span { margin-left: var(--space-3); }
  span > span { margin-left: 0; }
</style>
