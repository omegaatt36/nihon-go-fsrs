<script lang="ts">
  import { app } from '../controller.svelte';
  import AudioButton from '../components/AudioButton.svelte';
  import MnemonicCard from '../components/MnemonicCard.svelte';
  import type { CourseWordData } from '../models';

  let { data }: { data: CourseWordData } = $props();
</script>

<section class="word-detail card">
  <div class="word-head">
    <div>
      <p class="word-kanji" lang={app.targetLang}>{data.Word}</p>
      {#if data.Reading}<p class="word-kana" lang={app.targetLang}>{data.Reading}</p>{/if}
    </div>
    <AudioButton text={data.Word} />
  </div>
  {#if data.Lesson}<span class="chip">{app.t('course.lessonTitle', { number: data.Lesson })}</span>{/if}
  <p class="word-gloss">{data.Meaning}</p>
  <p class="hint">{app.t('courseWord.answers', { correct: data.Correct, wrong: data.Wrong })}</p>
</section>

{#key data.Word}
  <MnemonicCard itemKey={data.Word} allowed={data.MnemonicAllowed} saved={data.Mnemonic} />
{/key}
