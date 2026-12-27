<script lang="ts">
  import { app, type Screen } from '../controller.svelte';
  import { kanaSpeech } from '../audio';
  import { isListening } from '../settings';
  import { falseFriendNote, htmlLang, kanjiPromptMeaning, localizedCounterMeaning, type MessageKey } from '../i18n';
  import AudioButton from '../components/AudioButton.svelte';
  import ExplainWrong from '../components/ExplainWrong.svelte';
  import Gloss from '../components/Gloss.svelte';
  import Ruby from '../components/Ruby.svelte';
  import OnyomiSound from '../components/OnyomiSound.svelte';
  import NextButton from '../components/NextButton.svelte';
  import SpeakCheck from '../components/SpeakCheck.svelte';
  import ResultDetail from './ResultDetail.svelte';
  import OrderAnswer from './OrderAnswer.svelte';
  import TypedAnswer from './TypedAnswer.svelte';
  import WordDetail from '../components/WordDetail.svelte';
  import WriteAnswer from './WriteAnswer.svelte';

  // One screen for both phases: the question stays visible after the answer, so
  // feedback lands on the very thing that was asked rather than on a new page.
  let { screen }: { screen: Extract<Screen, { view: 'question' | 'result' }> } = $props();

  const q = $derived(screen.view === 'result' ? screen.question : screen.data);
  const result = $derived(screen.view === 'result' ? screen.data : null);
  const kind = $derived(screen.kind);
  const direction = $derived(q.Direction ?? '');
  const listening = $derived(isListening(direction));

  // reading → meaning and vocabulary listening have glosses as answers; meaning → kanji has one as the prompt.
  const glossOptions = $derived(kind === 'vocab' && (direction === 'reading_to_meaning' || direction === 'listening'));
  const glossPrompt = $derived(kind === 'vocab' && direction === 'meaning_to_reading');
  // A course's word and a drill the study app brought: a prompt the learner reads, an answer with its pronunciation.
  const appHint = $derived(app.appDrillHint(kind));
  const wordAnswer = $derived(kind === 'lesson_word' || !!appHint);
  // What these play is answered with its meaning, so its text waits for the result.
  const meaningListening = $derived((kind === 'sentence' || wordAnswer) && listening);
  // Otherwise the sentence drill shows a translation and asks for the sentence.
  const translationPrompt = $derived((kind === 'sentence' && !listening) || kind === 'order' || (wordAnswer && !listening));
  const answerLang = $derived(meaningListening ? htmlLang(app.locale) : app.targetLang);
  const sentence = $derived(kind === 'particle' || kind === 'cloze' || kind === 'grammar' ? q.Sentence : undefined);
  const twoColumns = $derived(!glossOptions && q.Options.every((option) => [...option].length <= 5));

  const kicker = $derived.by(() => {
    const labels = app.labels;
    const where = kind === 'kana' ? labels.set?.[q.Set ?? ''] : kind === 'sentence' || kind === 'grammar' || kind === 'order' || kind === 'lesson_word' ? (q.Lesson ? app.t('quiz.kicker.lesson', { lesson: q.Lesson }) : '') : q.Set === 'all' ? labels.vset?.all : q.Set?.toUpperCase();
    const how = meaningListening ? app.t('quiz.kicker.listening') : kind === 'sentence' || kind === 'order' || kind === 'lesson_word' ? '' : kind === 'grammar' ? q.Title : kind === 'vocab' ? labels.vdir?.[direction] : kind === 'kana' ? labels.direction?.[direction] : kind === 'adjective' ? labels.adjform?.[q.Form ?? ''] : kind === 'verb' ? labels.vbform?.[q.Form ?? ''] : kind === 'kanji' ? labels.kdir?.[direction] : '';
    return [q.FromDueQueue ? app.t('quiz.kicker.due') : '', app.isRetry ? app.t('quiz.kicker.retry') : '', app.kindTitle(kind), kind === 'kana' ? labels.mode?.[q.Mode ?? ''] : '', where, how].filter(Boolean).join(' · ');
  });

  const counterMeaning = $derived(localizedCounterMeaning(q.Counter, q.Meaning, app.locale));
  // Picking or writing a kanji starts from its readings, with the meaning as the clue.
  const kanjiFromReadings = $derived(kind === 'kanji' && direction !== 'read');
  const kanjiMeaning = $derived(kanjiPromptMeaning(q.Kanji, app.locale));
  // A false friend is flagged before the answer, so the learner does not trust the Chinese meaning, and explained after it.
  const falseFriend = $derived(kind === 'vocab' ? falseFriendNote(q.Word, app.locale) : '');

  // Handwriting keeps the drawing on screen after the answer, so it replaces the answer comparison.
  const writing = $derived((kind === 'kana' && direction === 'writing') || (kind === 'kanji' && direction === 'write'));
  const outcome = $derived<'correct' | 'skipped' | 'wrong' | null>(
    !result ? null : result.Correct ? 'correct' : result.Picked === '' ? 'skipped' : 'wrong',
  );
  const listeningBlocked = $derived(!result && listening && !app.listeningReady);
  const autoDelay = $derived(kind === 'kana' ? 900 : 2600);
  const learnLabels = $derived<{ title: MessageKey; hint: MessageKey }>(
    kind === 'grammar' ? { title: 'quiz.learn.grammarTitle', hint: 'quiz.learn.grammarHint' }
      : kind === 'sentence' || kind === 'order' ? { title: 'quiz.learn.sentenceTitle', hint: kind === 'order' ? 'quiz.learn.orderHint' : 'quiz.learn.sentenceHint' }
        : appHint ? { title: 'quiz.learn.itemTitle', hint: 'quiz.learn.itemHint' }
          : { title: 'quiz.learn.title', hint: 'quiz.learn.hint' },
  );
</script>

{#snippet verdictBlock()}
  {#if result && outcome}
    <div class="verdict" class:good={outcome === 'correct'} class:bad={outcome === 'wrong'} class:skipped={outcome === 'skipped'} role="status">
      <strong>
        {#if outcome === 'correct'}<span aria-hidden="true">✓ </span>{:else if outcome === 'wrong'}<span aria-hidden="true">× </span>{/if}{outcome === 'correct' ? app.t('quiz.verdict.correct') : outcome === 'skipped' ? app.t('quiz.verdict.revealed') : app.t('quiz.verdict.wrong')}
      </strong>
      {#if outcome !== 'correct'}<span>{app.retryQueued ? app.t('quiz.verdict.wrongQueued') : app.t('quiz.verdict.wrongDone')}</span>{/if}
    </div>
  {/if}
{/snippet}

<div class="quiz" class:answered={!!result && !writing}>
  {#if app.guide && app.guide.index < app.guide.steps.length}
    <p class="session-step">{app.t('quiz.sessionStep', { step: app.guide.index + 1, steps: app.guide.steps.length, name: app.guide.steps[app.guide.index].name })}</p>
  {/if}
  <p class="kicker">{kicker}</p>
  <label class="round-auto toggle">
    <span>{app.t('quiz.autoNext')} <small class="muted">{app.prefs.autoNext ? app.t('quiz.autoNextOn') : app.t('quiz.autoNextOff')}</small></span>
    <input type="checkbox" checked={app.prefs.autoNext} onchange={(event) => app.setPrefs({ autoNext: event.currentTarget.checked })} />
  </label>

  {#if app.learning && !result}
    <section class="learn" aria-labelledby="learn-title">
      <p class="chip accent" id="learn-title">{app.t(learnLabels.title)}</p>
      {#if kind === 'vocab' && q.Word}
        <WordDetail word={q.Word} />
      {:else if kind === 'grammar'}
        <div class="card learn-grammar">
          <p class="learn-text">{q.Title}</p>
          {#if q.Pattern}<p class="pattern" lang="ja">{q.Pattern}</p>{/if}
          {#if q.Note}<p>{q.Note}</p>{/if}
          {#if q.Example}
            <p class="learn-example" lang="ja">{q.Example.JA} <AudioButton audio={q.Example.Audio ?? ''} text={q.Example.JA} /></p>
            <p class="hint" lang={htmlLang(app.locale)}>{q.Example.ZH}</p>
          {/if}
        </div>
      {:else if kind === 'sentence' || kind === 'order'}
        <div class="card learn-sentence">
          <p class="learn-example" lang={app.targetLang}>{#if q.Ruby?.length}<Ruby segments={q.Ruby} />{:else}{q.Answer}{/if} <AudioButton audio={q.Audio ?? ''} text={q.Answer} /></p>
          <p lang={htmlLang(app.locale)}>{q.Prompt}</p>
        </div>
      {:else}
        <div class="card learn-word">
          <p class="learn-text" lang={app.targetLang}>{q.Answer} <AudioButton text={q.Answer} /></p>
          {#if q.Reading}<p class="hint reading" lang={app.targetLang}>{q.Reading}</p>{/if}
          <p lang={htmlLang(app.locale)}>{q.Prompt}</p>
        </div>
      {/if}
      <p class="hint" lang={htmlLang(app.locale)}>{app.t(learnLabels.hint)}</p>
      <div class="dock">
        <button class="btn primary block" onclick={() => app.learning = false}>{app.t('quiz.learn.ready')}</button>
      </div>
    </section>
  {:else}
  <section class="prompt" class:sentence class:gloss={glossPrompt} class:kana={kind === 'kana' || (kind === 'kanji' && direction === 'read') || kind === 'onyomi'} class:translation-prompt={translationPrompt} lang={glossPrompt || translationPrompt ? undefined : app.targetLang} aria-live="polite">
    {#if q.PromptAudio && listening}
      <AudioButton audio={q.Word?.Audio ?? q.Audio ?? ''} text={kind === 'kana' ? kanaSpeech(q.Glyph ?? '') : (q.Word?.Kana || q.Speech || q.Glyph || '')} big />
      {#if result && meaningListening}<p>{#if result.AnswerRuby?.length}<Ruby segments={result.AnswerRuby} />{:else}{q.Speech}{/if}{#if result.Reading} <span class="reading">{result.Reading}</span>{/if}</p>{/if}
      <p class="hint" lang={htmlLang(app.locale)}>{kind === 'kana' ? app.t('quiz.promptAudioKana') : kind === 'sentence' ? app.t('quiz.promptAudioSentence') : appHint ? app.appListenHint(kind) : direction === 'listening_to_word' ? app.t('quiz.promptAudioWord') : app.t('quiz.promptAudioVocab')}</p>
    {:else if sentence}
      <p>
        {sentence.Prefix}<span class="blank" class:filled={result}>{#if result?.AnswerRuby?.length}<Ruby segments={result.AnswerRuby} />{:else}{result ? sentence.Answer : '　'}{/if}</span>{sentence.Suffix}{#if result && (kind === 'particle' || kind === 'cloze')} <AudioButton audio={result.Audio ?? ''} text={result.Speech ?? (sentence.Prefix + sentence.Answer + sentence.Suffix)} />{/if}
      </p>
      <!-- The grammar drill's translation is its clue, so it shows before the answer. -->
      {#if result || kind === 'grammar'}<p class="translation" lang={htmlLang(app.locale)}>{sentence.Translation}</p>{/if}
    {:else if q.StemOnly && q.Affixes}
      <p>
        <span class="dim">{q.Affixes.Prefix}</span><u>{q.Affixes.Stem || q.Prompt}</u><span class="dim">{q.Affixes.Suffix}</span>
      </p>
      <p class="hint" lang={htmlLang(app.locale)}>{app.t('quiz.stemHint')}</p>
    {:else if kind === 'counter'}
      <p>{q.Prompt}</p>
      {#if counterMeaning}<p class="hint" lang={htmlLang(app.locale)}>{app.t('quiz.counterHint', { meaning: counterMeaning })}</p>{/if}
    {:else if q.Onyomi}
      <p>{q.Prompt}</p>
      <p class="hint sounds" lang={htmlLang(app.locale)}><OnyomiSound sound={q.Onyomi} /></p>
      {#if !result}<p class="hint" lang={htmlLang(app.locale)}>{app.t(q.Onyomi.Untaught ? 'quiz.onyomi.first' : 'quiz.onyomi.hint')}</p>{/if}
    {:else if kanjiFromReadings}
      <p>{q.Prompt}</p>
      {#if kanjiMeaning}<p class="hint" lang={htmlLang(app.locale)}>{app.t('quiz.kanjiMeaningHint', { meaning: kanjiMeaning })}</p>{/if}
    {:else if glossPrompt}
      <Gloss text={q.Prompt} />
    {:else if translationPrompt}
      <p>{q.Prompt}</p>
      <p class="hint" lang={htmlLang(app.locale)}>{kind === 'order' ? app.t('quiz.orderHint') : kind === 'lesson_word' ? app.t('quiz.lessonWordHint') : appHint || app.t('quiz.sentenceHint')}</p>
    {:else}
      {q.Prompt}
    {/if}
    {#if q.PromptAudio && !listening}<AudioButton audio={q.Word?.Audio ?? q.Audio ?? ''} text={kind === 'kana' ? kanaSpeech(q.Glyph ?? '') : (q.Word?.Kana ?? q.Glyph ?? '')} />{/if}
  </section>
  {#if falseFriend}
    <p class="hint false-friend" lang={htmlLang(app.locale)}><span class="chip accent">{app.t('quiz.falseFriend')}</span>{#if result} {falseFriend}{/if}</p>
  {/if}

  {#if result?.Onyomi}
    <!-- The options below mark both readings, which leaves room for the rule above the Next button. -->
    {@render verdictBlock()}
  {:else if result && !writing}
    <section class="compare" role="status">
      {#if outcome === 'skipped'}
        <p class="skipped"><span class="label">{app.t('quiz.compare.yours')}</span><span class="skip-tag">{app.t('quiz.compare.unanswered')}</span></p>
      {:else}
        <p class:theirs={outcome === 'wrong'}><span class="label">{app.t('quiz.compare.yours')}</span><span class="value">{#if glossOptions}<Gloss text={result.Picked} inline />{:else}<span lang={answerLang}>{result.Picked}</span>{/if}</span></p>
      {/if}
      <p class="ours"><span class="label">{app.t('quiz.compare.correct')}</span><span class="value">{#if glossOptions}<Gloss text={q.Answer} inline />{:else}<span lang={answerLang}>{#if result.AnswerRuby?.length && !meaningListening}<Ruby segments={result.AnswerRuby} />{:else}{q.Answer}{/if}</span>{/if}</span>{#if (kind === 'sentence' && !listening) || kind === 'order' || (wordAnswer && !listening)} <AudioButton audio={result.Audio ?? ''} text={result.Speech ?? q.Answer} />{/if}</p>
      {#if wordAnswer && !listening && result.Reading}<p class="hint reading" lang={app.targetLang}>{result.Reading}</p>{/if}
    </section>
    {@render verdictBlock()}
    {#if kind === 'sentence' || kind === 'order'}{#key q.ItemKey}<SpeakCheck text={q.Speech || q.Answer} />{/key}{/if}
  {/if}

  {#if screen.typed}
    {#if !result}
      {#if q.Recall}<p class="hint recall" lang={htmlLang(app.locale)}>{app.t('quiz.recall.hint')}</p>{/if}
      <TypedAnswer {q} />
    {/if}
  {:else if kind === 'order'}
    {#if !result}{#key q.ItemKey}<OrderAnswer {q} />{/key}{/if}
  {:else if writing}
    {#key q}<WriteAnswer {q} done={!!result} />{/key}
  {:else}
    <div class="opts" class:two={twoColumns} role="group" aria-label={app.t('quiz.optionsAria')}>
      {#each q.Options as option, index}
        <button
          class="opt"
          class:good={result && (option === q.Answer || (result.Correct && option === result.Picked))}
          class:bad={result && !result.Correct && option === result.Picked}
          class:dim={result && option !== q.Answer && option !== result.Picked}
          disabled={!!result || app.pending || listeningBlocked || app.answerToRetry !== null}
          onclick={() => app.answer(option)}
        >
          <kbd aria-hidden="true">{index + 1}</kbd>
          {#if glossOptions}<Gloss text={option} inline />{:else}<span lang={answerLang}>{option}</span>{/if}
        </button>
      {/each}
    </div>
    {#if !result}
      <button class="btn ghost block skip" disabled={app.pending || listeningBlocked || app.answerToRetry !== null} onclick={() => app.answer('')}>{app.t('quiz.dontKnow')}</button>
    {/if}
  {/if}

  {#if !result && app.answerToRetry !== null}
    <section class="card" role="alert">
      <p>{app.t('quiz.retryNotice', { picked: app.answerToRetry || app.t('quiz.dontKnow') })}</p>
      <button class="btn primary block" disabled={app.pending || listeningBlocked} onclick={() => app.answer(app.answerToRetry ?? '')}>{app.t('quiz.retrySubmit')}</button>
    </section>
  {/if}

  {#if !result && listening}
    <p class="hint">{listeningBlocked ? app.t('quiz.listening.blocked') : app.t('quiz.listening.ready')}</p>
    <button class="btn ghost block" disabled={app.pending || app.answerToRetry !== null} onclick={() => app.skipTechnical()}>{app.t('quiz.listening.skip')}</button>
  {/if}

  {#if result}
    {#if writing}{@render verdictBlock()}{/if}
    <ResultDetail {kind} {q} {result} />
    {#if !result.Correct && result.Explain}
      {#key result.Explain}<ExplainWrong ticket={result.Explain} />{/key}
    {/if}
    <div class="dock">
      <NextButton label={app.roundDone ? app.t('quiz.next.done') : app.firstAttemptsDone ? app.t('quiz.next.retry') : app.t('quiz.next.next')} auto={result.Correct && !result.Onyomi?.Untaught && app.prefs.autoNext && !app.roundDone} ms={autoDelay} />
    </div>
  {/if}
  {/if}
</div>

<style>
  .learn { display: grid; gap: var(--space-2); }
  .learn .chip { justify-self: start; margin: 0; }
  .learn-text { font-size: var(--text-heading); margin: 0; }
  .learn-grammar .pattern { font-size: var(--text-title); font-weight: 600; }
  .learn-example { font-size: var(--text-title); }
</style>
