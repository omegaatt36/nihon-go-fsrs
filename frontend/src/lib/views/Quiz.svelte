<script lang="ts">
  import { app, type Screen } from '../controller.svelte';
  import AudioButton from '../components/AudioButton.svelte';
  import Gloss from '../components/Gloss.svelte';
  import NextButton from '../components/NextButton.svelte';
  import SpeakCheck from '../components/SpeakCheck.svelte';
  import ResultDetail from './ResultDetail.svelte';
  import OrderAnswer from './OrderAnswer.svelte';
  import TypedAnswer from './TypedAnswer.svelte';
  import WriteAnswer from './WriteAnswer.svelte';

  // One screen for both phases: the question stays visible after the answer, so
  // feedback lands on the very thing that was asked rather than on a new page.
  let { screen }: { screen: Extract<Screen, { view: 'question' | 'result' }> } = $props();

  const q = $derived(screen.view === 'result' ? screen.question : screen.data);
  const result = $derived(screen.view === 'result' ? screen.data : null);
  const kind = $derived(screen.kind);
  const direction = $derived(q.Direction ?? '');

  // reading → meaning and vocabulary listening have glosses as answers; meaning → kanji has one as the prompt.
  const glossOptions = $derived(kind === 'vocab' && (direction === 'reading_to_meaning' || direction === 'listening'));
  const glossPrompt = $derived(kind === 'vocab' && direction === 'meaning_to_reading');
  // The sentence drill shows a Chinese translation and asks for the Japanese sentence.
  const translationPrompt = $derived(kind === 'sentence' || kind === 'order');
  const sentence = $derived(kind === 'particle' || kind === 'cloze' || kind === 'grammar' ? q.Sentence : undefined);
  const twoColumns = $derived(!glossOptions && q.Options.every((option) => [...option].length <= 5));

  const kicker = $derived.by(() => {
    const labels = app.labels;
    const where = kind === 'kana' ? labels.set?.[q.Set ?? ''] : kind === 'sentence' || kind === 'grammar' || kind === 'order' ? (q.Lesson ? `第 ${q.Lesson} 課` : '') : q.Set?.toUpperCase();
    const how = kind === 'sentence' || kind === 'order' ? '' : kind === 'grammar' ? q.Title : kind === 'vocab' ? labels.vdir?.[direction] : kind === 'kana' ? labels.direction?.[direction] : kind === 'adjective' ? labels.adjform?.[q.Form ?? ''] : labels.vbform?.[q.Form ?? ''];
    return [q.FromDueQueue ? '今日複習' : '', app.isRetry ? '錯題重試（不計分）' : '', labels.ui?.[kind], kind === 'kana' ? labels.mode?.[q.Mode ?? ''] : '', where, how].filter(Boolean).join(' · ');
  });

  // Handwriting keeps the drawing on screen after the answer, so it replaces the answer comparison.
  const writing = $derived(kind === 'kana' && direction === 'writing');
  const listeningBlocked = $derived(!result && direction === 'listening' && !app.listeningReady);
  const autoDelay = $derived(kind === 'kana' ? 900 : 2600);
</script>

<div class="quiz">
  <p class="kicker">{kicker}</p>
  <label class="round-auto toggle">
    <span>答對後自動換題 <small class="muted">{app.prefs.autoNext ? '已開啟；可隨時暫停' : '已關閉；按下一題繼續'}</small></span>
    <input type="checkbox" checked={app.prefs.autoNext} onchange={(event) => app.setPrefs({ autoNext: event.currentTarget.checked })} />
  </label>

  <section class="prompt" class:sentence class:gloss={glossPrompt} class:kana={kind === 'kana'} class:translation-prompt={translationPrompt} lang={glossPrompt || translationPrompt ? undefined : 'ja'} aria-live="polite">
    {#if q.PromptAudio && direction === 'listening'}
      <AudioButton audio={q.Word?.Audio ?? q.Audio ?? ''} text={q.Word?.Kana ?? q.Glyph ?? ''} big />
      <p class="hint">{kind === 'kana' ? '聽發音，選出假名' : '聽發音，選出意思'}</p>
    {:else if sentence}
      <p>
        {sentence.Prefix}<span class="blank" class:filled={result}>{result ? sentence.Answer : '　'}</span>{sentence.Suffix}
      </p>
      <!-- The grammar drill's translation is its clue, so it shows before the answer. -->
      {#if result || kind === 'grammar'}<p class="translation">{sentence.Translation}</p>{/if}
    {:else if q.StemOnly && q.Affixes}
      <p>
        <span class="dim">{q.Affixes.Prefix}</span><u>{q.Affixes.Stem || q.Prompt}</u><span class="dim">{q.Affixes.Suffix}</span>
      </p>
      <p class="hint">底線部分怎麼念？</p>
    {:else if kind === 'counter'}
      <p>{q.Prompt}</p>
      {#if q.Meaning}<p class="hint" lang="zh-Hant">{q.Meaning}・選出正確念法</p>{/if}
    {:else if glossPrompt}
      <Gloss text={q.Prompt} />
    {:else if translationPrompt}
      <p>{q.Prompt}</p>
      <p class="hint">{kind === 'order' ? '把下面的詞組依序點回去，排成這句日文' : '選出意思相同的日文句子'}</p>
    {:else}
      {q.Prompt}
    {/if}
    {#if q.PromptAudio && direction !== 'listening'}<AudioButton audio={q.Word?.Audio ?? q.Audio ?? ''} text={q.Word?.Kana ?? q.Glyph ?? ''} />{/if}
  </section>

  {#if result && !writing}
    <section class="compare" role="status">
        <p class:theirs={!result.Correct}><span class="label">你的答案</span>{#if glossOptions && result.Picked}<Gloss text={result.Picked} inline />{:else}<span lang="ja">{result.Picked || '（未作答）'}</span>{/if}</p>
        <p class="ours"><span class="label">正確答案</span>{#if glossOptions}<Gloss text={q.Answer} inline />{:else}<span lang="ja">{q.Answer}</span>{/if}{#if kind === 'sentence' || kind === 'order'} <AudioButton text={q.Answer} />{/if}</p>
        {#if kind === 'sentence' || kind === 'order'}{#key q.Answer}<SpeakCheck text={q.Answer} />{/key}{/if}
    </section>
  {/if}

  {#if screen.typed}
    {#if !result}<TypedAnswer {q} />{/if}
  {:else if kind === 'order'}
    {#if !result}{#key q.ItemKey}<OrderAnswer {q} />{/key}{/if}
  {:else if writing}
    {#key q}<WriteAnswer {q} done={!!result} />{/key}
  {:else}
    <div class="opts" class:two={twoColumns} role="group" aria-label="選項">
      {#each q.Options as option, index}
        <button
          class="opt"
          class:good={result && option === q.Answer}
          class:bad={result && !result.Correct && option === result.Picked}
          class:dim={result && option !== q.Answer && option !== result.Picked}
          disabled={!!result || app.pending || listeningBlocked || app.answerToRetry !== null}
          onclick={() => app.answer(option)}
        >
          <kbd aria-hidden="true">{index + 1}</kbd>
          {#if glossOptions}<Gloss text={option} inline />{:else}<span lang="ja">{option}</span>{/if}
        </button>
      {/each}
    </div>
    {#if !result}
      <button class="btn ghost block skip" disabled={app.pending || listeningBlocked || app.answerToRetry !== null} onclick={() => app.answer('')}>我不知道</button>
    {/if}
  {/if}

  {#if !result && app.answerToRetry !== null}
    <section class="card" role="alert">
      <p>答案尚未確認儲存，請重試送出相同答案：{app.answerToRetry || '（我不知道）'}</p>
      <button class="btn primary block" disabled={app.pending || listeningBlocked} onclick={() => app.answer(app.answerToRetry ?? '')}>重試送出答案</button>
    </section>
  {/if}

  {#if !result && direction === 'listening'}
    <p class="hint">{listeningBlocked ? '播放完成後即可作答。' : '已播放，可以作答或重播。'}</p>
    <button class="btn ghost block" disabled={app.pending || app.answerToRetry !== null} onclick={() => app.skipTechnical()}>音訊有問題，跳過（不計分）</button>
  {/if}

  {#if result}
    <div class="verdict" class:good={result.Correct} class:bad={!result.Correct} role="status">
      <strong>{result.Correct ? '答對了' : result.Picked === '' ? '先記起來' : '答錯了'}</strong>
      {#if !result.Correct}<span>{app.retryQueued ? '已加入錯題重試；完成新題後會補練未出現的錯題' : '本回合重試已完成，可在結果頁再次練習'}</span>{/if}
    </div>
    <ResultDetail {kind} {q} {result} />
    <div class="dock">
      <NextButton label={app.roundDone ? '看本回合結果' : app.firstAttemptsDone ? '繼續錯題重試' : '下一題'} auto={result.Correct && app.prefs.autoNext && !app.roundDone} ms={autoDelay} />
    </div>
  {/if}
</div>
