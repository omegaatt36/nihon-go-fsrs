<script lang="ts">
  import { app } from '../controller.svelte';
  import type { Segment, Word } from '../models';
  import { parseRuby } from '../ruby';
  import AudioButton from './AudioButton.svelte';
  import Gloss from './Gloss.svelte';
  import Pitch from './Pitch.svelte';
  import Ruby from './Ruby.svelte';
  import SpeakCheck from './SpeakCheck.svelte';

  // Sentence drills already show their own sentence above, so `compact` drops the example.
  let { word, example, compact = false }: { word: Word; example?: Segment[] | null; compact?: boolean } = $props();
</script>

<section class="word-detail card">
  <div class="word-head">
    <div>
      <p class="word-kanji" lang="ja">{word.Kanji}</p>
      <p class="word-kana" lang="ja"><Pitch kana={word.Kana} pitch={word.Pitch} /></p>
      {#if word.Romaji}<p class="muted small">{word.Romaji}</p>{/if}
    </div>
    <AudioButton audio={word.Audio} text={word.Kana} />
  </div>
  {#if word.Level}<span class="chip">{word.Level}</span>{/if}
  <p class="word-gloss"><Gloss text={word.Simple} /></p>
  {#key word.Kana}<SpeakCheck text={word.Kanji || word.Kana} kana={word.Kana} />{/key}
  {#if !compact}
    {#if word.English}<details><summary>{app.t('word.dictionary')}</summary><p>{word.English}</p></details>{/if}
    {#if word.ExampleJP}
      <div class="example">
        <p lang="ja"><Ruby segments={example || parseRuby(word.ExampleJP)} /></p>
        {#if word.ExampleEN}<details><summary>{app.t('word.translation')}</summary><p>{word.ExampleEN}</p></details>{/if}
      </div>
    {/if}
  {/if}
</section>
