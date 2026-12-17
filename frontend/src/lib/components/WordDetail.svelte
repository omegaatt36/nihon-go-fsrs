<script lang="ts">
  import { app } from '../controller.svelte';
  import { localizedWordGloss } from '../i18n';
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
  {#if word.PitchDemoAudio}
    <div class="pitch-demo">
      <span class="chip">{app.t('word.pitchDemo')}</span>
      {#if word.PitchDemoText}<span lang="ja">{word.PitchDemoText}</span>{/if}
      <AudioButton audio={word.PitchDemoAudio} text={word.PitchDemoText ?? ''} />
    </div>
  {/if}
  {#if word.Level}<span class="chip">{word.Level}</span>{/if}
  <p class="word-gloss"><Gloss text={localizedWordGloss(word, app.locale)} /></p>
  {#key word.Kana}<SpeakCheck text={word.Kanji || word.Kana} kana={word.Kana} />{/key}
  {#if !compact}
    {#if word.English}<details><summary>{app.t('word.dictionary')}</summary><p>{word.English}</p></details>{/if}
    {#if word.ExampleJP}
      {@const exampleSegments = example || parseRuby(word.ExampleJP)}
      <div class="example">
        <div class="example-row">
          <p lang="ja"><Ruby segments={exampleSegments} /></p>
          <AudioButton audio={word.ExampleAudio ?? ''} text={exampleSegments.map((s) => s.Text).join('')} />
        </div>
        {#if word.ExampleEN}<details><summary>{app.t('word.translation')}</summary><p>{word.ExampleEN}</p></details>{/if}
      </div>
    {/if}
  {/if}
</section>

<style>
  .pitch-demo { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin: var(--space-2) 0; }
  .example-row { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--space-2); }
  .example-row p { min-width: 0; flex: 1; }
</style>
