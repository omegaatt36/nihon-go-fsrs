<script lang="ts">
  import Icon from '../components/Icon.svelte';
  import LearningDay from '../components/LearningDay.svelte';
  import WeeklyRecap from '../components/WeeklyRecap.svelte';
  import { app } from '../controller.svelte';
  import { deviceTimezone } from '../auth';
  import { soFar } from '../guided-session';
  import { localizedTrackShort } from '../i18n';
  import type { BuiltinKind, CourseTrack, DrillCard, HomeData, Kind } from '../models';
  import { finishedReading } from '../reading-progress';
  import { lessonRange, planInputs } from '../tracks';

  let { data }: { data: HomeData } = $props();

  // A glyph from the very thing being drilled stands in for an icon.
  const BADGE: Record<BuiltinKind, string> = { kana: 'あ', vocab: '語', verb: '動', adjective: '形', particle: 'は', cloze: '文', sentence: '句', grammar: '法', order: '序', counter: '数', kanji: '漢', onyomi: '音', lesson_word: '詞' };
  const percent = (have: number, total: number) => (total ? Math.round((have / total) * 100) : 0);

  const reviewed = (kind: Kind) => !app.prefs.reviewOff.includes(kind);
  const dueByKind = $derived(data.Cards.filter((card) => card.Due.Show && card.Due.Count > 0));
  const plan = $derived(planInputs(data, app.prefs.reviewOff, app.prefs.focus));
  const reviewDue = $derived(plan.due);
  const tracks = $derived(data.Tracks ?? []);
  const track = $derived(plan.track);
  $effect(() => {
    app.homeTrack = track?.ID ?? '';
  });
  const reviewScope = $derived(dueByKind.length > 1 || !reviewDue);
  // A new learner sees the drills they can start with and those they have begun; the rest wait one tap away.
  const STARTER: ReadonlySet<Kind> = new Set(['kana', 'vocab']);
  // A learner who reads kanji learns readings through words, so the kanji drill waits with the later ones.
  // The on'yomi drill is for learners who already read kanji, once they have begun the kana its answers are written in.
  const readsKanji = $derived(app.locale === 'zh-TW' || app.settings.vocab.direction === 'by_shape');
  const kanaStarted = $derived(data.Cards.some((card) => card.Kind === 'kana' && card.Started));
  const shown = (card: DrillCard) => (card.Started || STARTER.has(card.Kind) || (card.Kind === 'onyomi' && readsKanji && kanaStarted)) && !(card.Kind === 'kanji' && app.settings.vocab.direction === 'by_shape');
  const shownCards = $derived(data.Cards.filter(shown));
  const laterCards = $derived(data.Cards.filter((card) => !shown(card)));
  const trackTitle = $derived(track ? (track.Words ? app.t('home.track.wordsTitle', { level: track.Words.Label }) : track.Title) : '');

  // The first readable passage not marked as read on this device.
  const readable = $derived(data.Readable?.find((passage) => !finishedReading(app.config?.UserID ?? '', 'n5', passage.ID)));

  function toggleReview(kind: Kind): void {
    const { reviewOff } = app.prefs;
    app.setPrefs({ reviewOff: reviewed(kind) ? [...reviewOff, kind] : reviewOff.filter((k) => k !== kind) });
  }

  /** Names the lesson a finished lesson leads to: the next one, or the next book's first. */
  function nextLessonLabel(c: CourseTrack): string {
    const next = c.Next;
    if (!next) return '';
    if (next.Course === c.ID) return app.t('home.course.nextLesson', { lesson: next.Lesson });
    return next.Volume > 0 ? app.t('home.course.nextVolume', { volume: next.Volume }) : app.t('home.course.nextBook');
  }

  function deviceZone(event: MouseEvent): void {
    const input = (event.currentTarget as HTMLElement).closest('form')?.querySelector<HTMLInputElement>('[name=timezone]');
    if (input) input.value = deviceTimezone();
  }
</script>

<header class="home-head">
  <h1 class="brand">nihon<span>-go-fsrs</span></h1>
  {#if data.Streak.Show && (data.Streak.DaysThisWeek > 0 || data.Streak.Weeks > 0)}
    <span class="streaks">
      <span class="chip streak" title={app.t('home.streakTitle', { goal: data.Streak.WeekGoal })}><Icon name="streak" />{app.t('home.streak', { days: data.Streak.DaysThisWeek })}</span>
      {#if data.Streak.Weeks > 0}<span class="chip streak" title={app.t('home.streakWeeksTitle', { goal: data.Streak.WeekGoal })}>{app.t('home.streakWeeks', { weeks: data.Streak.Weeks })}</span>{/if}
    </span>
  {/if}
</header>

<!-- An unfinished round takes the one main button; everything else picks up after it. -->
{#if app.unfinished}
  {@const round = soFar(app.unfinished.guide, app.unfinished.session)}
  <section class="card resume" aria-labelledby="resume-title">
    <h2 id="resume-title">{app.t(app.unfinished.guide ? 'home.resume.sessionTitle' : 'home.resume.title')}</h2>
    <p class="hint">{app.t('home.resume.body', { answered: round.total, correct: round.correct })}</p>
    <button class="btn primary block" disabled={app.pending} onclick={() => app.resumeRound()}>{app.t('home.resume.continue')}</button>
    <button class="text-link" disabled={app.pending} onclick={() => app.finishRound()}>{app.t('home.resume.finish')}</button>
  </section>
{/if}

{#if data.Day}
  <LearningDay day={data.Day} {track} due={reviewDue} beginner={plan.beginner} quiet={!!app.unfinished} />
{/if}

{#if data.DueAvailable && (!data.Day || reviewScope)}
  <section class="card" class:hero={!data.Day} class:compact-due={!!data.Day}>
    <!-- Today's plan already ends with the review, so it keeps the one main button. -->
    {#if !data.Day}
      <p class="hero-count"><strong>{reviewDue}</strong> {app.t('home.due.countLabel')}</p>
      <p class="hint">{app.t('home.due.hint')}</p>
      <button class="btn block" class:primary={!app.unfinished} disabled={app.pending || reviewDue === 0} onclick={() => app.startReview()}>{app.t('home.due.start')}</button>
    {/if}
    {#if reviewScope}
      <details class="review-scope">
        <summary>{app.t('home.due.scopeSummary')}</summary>
        <div class="review-filter" role="group" aria-label={app.t('home.due.filterAria')}>
          {#each dueByKind as card}
            <button class="chip" class:off={!reviewed(card.Kind)} aria-pressed={reviewed(card.Kind)} onclick={() => toggleReview(card.Kind)}>{app.kindTitle(card.Kind)} {card.Due.Count}</button>
          {/each}
        </div>
        <p class="hint">{app.t('home.due.filterHint')}</p>
      </details>
    {/if}
  </section>
{:else if !data.Day && data.LearningState === 'completed'}
  <p class="day-note">{app.t('home.completedToday', { count: data.TodayAnswers })}</p>
{:else if data.LearningState === 'unavailable'}
  <section class="hero card calm">
    <p class="hero-count">{app.t('home.progress.unavailableTitle')}</p>
    <p class="hint">{app.t('home.progress.unavailableBody')}</p>
    <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('home.progress.reload')}</button>
  </section>
{/if}

{#if data.Recap && !app.recapClosed(data.Recap.Week.Start)}
  <WeeklyRecap recap={data.Recap} />
{/if}

{#if data.CoursesAvailable}
  <button class="text-link textbook-entry" disabled={app.pending} onclick={() => app.go('/ui/courses')}>{app.t('courses.title')}</button>
{/if}

<nav class="tiles" aria-label={app.t('home.shortcuts')}>
  <button class="tile" disabled={app.pending} onclick={() => app.go('/ui/review')}><Icon name="target" />{app.t('home.tiles.review')}</button>
  <button class="tile" disabled={app.pending} onclick={() => app.go('/ui/stats')}><Icon name="stats" />{app.t('home.tiles.stats')}</button>
  {#if data.WordListAvailable}<button class="tile" disabled={app.pending} onclick={() => app.go('/ui/browse')}><Icon name="book" />{app.t('home.tiles.browse')}</button>{/if}
  <button class="tile" disabled={app.pending} onclick={() => app.go('/ui/preferences')}><Icon name="settings" />{app.t('home.tiles.preferences')}</button>
</nav>

{#if track}
  <section class="focus" aria-labelledby="focus-title">
    <h2 class="section-title" id="focus-title">{app.t('home.track.focusTitle')}</h2>
    {#if tracks.length > 1}
      <div class="track-picker" role="group" aria-label={app.t('home.track.focusAria')}>
        {#each tracks as t}
          <button aria-pressed={t.ID === track.ID} disabled={app.pending} onclick={() => app.setPrefs({ focus: t.ID })}>{localizedTrackShort(t, app.locale)}</button>
        {/each}
      </div>
    {/if}

    <article class="card track">
      {#if track.Words}
        {@const w = track.Words}
        {#if w.Learned === w.Total}
          <p class="hero-count">{app.t('home.track.allMastered', { title: trackTitle })}</p>
          <p class="hint">{app.t('home.track.allMasteredHint')}</p>
        {:else}
          <div class="plan-head">
            <strong>{trackTitle}</strong>
            <span>{app.t('home.track.mastered', { learned: w.Learned, total: w.Total })}</span>
          </div>
          <div class="bar" role="progressbar" aria-label={app.t('home.track.masteredAria', { title: trackTitle })} aria-valuemin="0" aria-valuemax={w.Total} aria-valuenow={w.Learned}>
            <span style:width="{percent(w.Learned, w.Total)}%"></span>
          </div>
          <p class="hint">{app.t('home.track.wordsHint', { learning: w.Learning, unseen: w.Unseen })}{#if w.DaysLeft > 0}{app.t('home.track.wordsHintDays', { days: w.DaysLeft })}{/if}</p>
          <button class="btn block" class:primary={!data.Day && !app.unfinished} disabled={app.pending} onclick={() => app.startWordPath(w.Set)}>{app.t('home.track.continueWords', { level: w.Label })}</button>
        {/if}
      {:else if track.Course}
        {@const c = track.Course}
        <div class="plan-head">
          <strong>{c.Volumes > 1 && c.Volume > 0 ? app.t('home.course.volumeLessonHeading', { volume: c.Volume, lesson: c.CurrentLesson }) : app.t('home.course.lessonHeading', { lesson: c.CurrentLesson })}{#if c.LessonTitle && c.LessonTitle !== `第 ${c.CurrentLesson} 課` && c.LessonTitle !== `Lesson ${c.CurrentLesson}`}　{c.LessonTitle}{/if}</strong>
          <span>{app.t('home.course.lessonCount', { count: c.Lessons })}</span>
        </div>
        <p class="track-book muted">{c.VolumeTitle}</p>
        {#if c.LessonTotal > 0}
          <div class="bar" role="progressbar" aria-label={app.t('home.course.lessonAria', { lesson: c.CurrentLesson })} aria-valuemin="0" aria-valuemax={c.LessonTotal} aria-valuenow={c.LessonLearned}>
            <span style:width="{percent(c.LessonLearned, c.LessonTotal)}%"></span>
          </div>
          <p class="hint">{app.t(c.Volumes > 1 ? 'home.course.progressSeries' : 'home.course.progress', { total: c.LessonTotal, learned: c.LessonLearned, learning: c.LessonLearning, bookLearned: c.Learned, bookTotal: c.Total })}</p>
          {#if c.CanDo.Done || c.Check?.Passed}
            <p class="hint">✓ {c.CanDo.Done ? app.t('home.course.canDoDone', { lesson: c.CurrentLesson }) : app.t('home.course.checkPassed', { lesson: c.CurrentLesson })}</p>
            {#if c.Next}<button class="btn block" disabled={app.pending} onclick={() => c.Next && app.advanceLesson(c.Next.Course, c.Next.Lesson)}>{nextLessonLabel(c)}</button>{/if}
          {:else}
            {#if c.CanDo.Sentences}<p class="hint">{app.t('home.course.canDo', { understood: c.CanDo.Understood, sentences: c.CanDo.Sentences })}</p>{/if}
            {#if c.Check?.Ready}
              <p class="hint">{c.Check.Total ? app.t('home.course.checkBest', { correct: c.Check.Correct, total: c.Check.Total }) : app.t('home.course.checkHint')}</p>
              <button class="btn block" disabled={app.pending} onclick={() => app.startLessonCheck(c.ID, c.CurrentLesson)}>{app.t('home.course.check', { lesson: c.CurrentLesson })}</button>
            {/if}
          {/if}
          <div class="actions">
            {#if !(data.Day && c.Today?.length)}<button class="btn block" class:primary={!data.Day && !app.unfinished} disabled={app.pending} onclick={() => app.startCourse(c.ID, c.CurrentLesson, true)}>{app.t('home.course.practiceCurrent', { lesson: c.CurrentLesson })}</button>{/if}
            {#if c.CurrentLesson > 1}<button class="btn block" disabled={app.pending} onclick={() => app.startCourse(c.ID, c.CurrentLesson)}>{app.t('home.course.reviewRange', { range: lessonRange(c.CurrentLesson) })}</button>{/if}
          </div>
        {:else}
          <p class="hint">{app.t('home.course.allDoneHint', { learned: c.Learned, total: c.Total })}</p>
          {#if c.CurrentLesson > 1}<button class="btn block" disabled={app.pending} onclick={() => app.startCourse(c.ID, c.CurrentLesson)}>{app.t('home.course.reviewRange', { range: lessonRange(c.CurrentLesson) })}</button>{/if}
        {/if}
        <button class="text-link" disabled={app.pending} onclick={() => app.go(`/ui/course?id=${c.ID}`)}>{app.t('home.course.manageLink')}</button>
      {/if}

      {#if data.PlanAvailable && data.Plan}
        {@const plan = data.Plan}
        <p class="today-line">{app.t('home.plan.todayNew', { introduced: plan.Introduced, limit: Math.max(plan.NewLimit + plan.ExtraToday, plan.Introduced) })}</p>
        {#if data.MoreNewItems}<button class="text-link" disabled={app.pending} onclick={() => app.learnMoreToday()}>{app.t('home.plan.more', { count: data.MoreNewItems })}</button>{/if}
      {/if}
    </article>

  </section>
{/if}

{#if data.LearningState === 'new' && !data.Day && data.Cards.some((card) => card.Kind === 'kana')}
  <section class="card kana-start">
    <p class="hero-count">{app.t('home.kanaStart.title')}</p>
    <p class="hint">{app.t('home.kanaStart.hint')}</p>
    <button class="btn block" class:primary={!track && !app.unfinished} disabled={app.pending} onclick={() => app.startHiragana()}>{app.t('home.kanaStart.button')}</button>
  </section>
{/if}

{#if data.ReadingAvailable || data.LiveAvailable || data.RolePlayAvailable}
<section aria-labelledby="activities-title">
  <h2 class="section-title" id="activities-title">{app.t('home.activities')}</h2>
  <div class="grouped-list">
    {#if readable}
      <button class="activity" disabled={app.pending} onclick={() => app.go(`/ui/reading?source=n5&id=${readable.ID}`)}>
        <Icon name="check" />{app.t('home.readable', { title: readable.Title })}<Icon name="next" />
      </button>
    {/if}
    {#if data.Resting}
      <button class="activity" disabled={app.pending} onclick={() => app.go('/ui/review')}>
        <Icon name="target" />{app.t('home.resting', { count: data.Resting })}<Icon name="next" />
      </button>
    {/if}
    {#if data.ReadingAvailable}
      <button class="activity" disabled={app.pending} onclick={() => app.go('/ui/reading')}>
        <Icon name="reading" />{app.t('home.tools.reading')}<Icon name="next" />
      </button>
    {/if}
    {#if data.LiveAvailable}
      <button class="activity" disabled={app.pending} onclick={() => app.go('/ui/live')}>
        <Icon name="mic" />{app.t('home.tools.live')}<Icon name="next" />
      </button>
    {/if}
    {#if data.RolePlayAvailable}
      <button class="activity" disabled={app.pending} onclick={() => app.go('/ui/role-play')}>
        <Icon name="chat" />{app.t('home.tools.rolePlay')}<Icon name="next" />
      </button>
    {/if}
  </div>
</section>
{/if}

{#snippet drill(card: DrillCard)}
  {@const title = app.kindTitle(card.Kind)}
  <article class="drill">
    <button class="drill-main" disabled={app.pending} onclick={() => app.startDrill(card.Kind)}>
      <span class="badge" lang={app.appDrill(card.Kind) ? undefined : 'ja'} aria-hidden="true">{app.appDrill(card.Kind)?.Badge ?? BADGE[card.Kind as BuiltinKind]}</span>
      <span class="drill-body">
        <strong>{title}</strong>
        {#if card.Coverage.Show}
          <span class="bar thin" aria-hidden="true"><span style:width="{percent(card.Coverage.Have, card.Coverage.Total)}%"></span></span>
          <small class="muted">{app.t('home.drills.mastered', { have: card.Coverage.Have, total: card.Coverage.Total })}</small>
        {/if}
      </span>
      {#if card.Due.Show && card.Due.Count > 0}<span class="chip due">{app.t('home.drills.dueChip', { count: card.Due.Count })}</span>{/if}
    </button>
    <button class="drill-gear" aria-label={app.t('home.drills.settingsAria', { title })} disabled={app.pending} onclick={() => app.go(`/ui/params?kind=${card.Kind}`)}><Icon name="settings" /></button>
  </article>
{/snippet}

<section aria-labelledby="drills-title">
  <h2 class="section-title" id="drills-title">{app.t('home.drills.title')}</h2>
  <div class="drills grouped-list">
    {#each shownCards as card}{@render drill(card)}{/each}
  </div>
  {#if laterCards.length}
    <details class="later-drills">
      <summary>{app.t('home.drills.later', { count: laterCards.length })}</summary>
      <div class="drills grouped-list">
        {#each laterCards as card}{@render drill(card)}{/each}
      </div>
    </details>
  {/if}
</section>

<details class="card more">
  <summary>{app.t('home.moreTools')}</summary>

  {#if data.MockAvailable}
    <div class="more-tools">
      <button class="btn" disabled={app.pending} onclick={() => app.go('/ui/mock?set=n5')}>{app.t('home.tools.mock')}</button>
    </div>
  {/if}

  {#if data.PlanAvailable && data.Plan}
    {@const plan = data.Plan}
    <details>
      <summary>{app.t('home.plan.summary')}</summary>
      <form onsubmit={(event) => app.submitForm(event, '/ui/daily-plan')}>
        <label class="field">{app.t('home.plan.dailyLimit')}<input type="number" inputmode="numeric" name="new_limit" min="0" max="100" value={plan.NewLimit} required /></label>
        <label class="field">{app.t('home.plan.timezone')}<input name="timezone" value={plan.Timezone} required /></label>
        <button type="button" class="btn block" onclick={deviceZone}>{app.t('home.plan.useDeviceZone')}</button>
        <button class="btn primary block" disabled={app.pending}>{app.t('home.plan.save')}</button>
      </form>
    </details>
  {/if}

  <nav class="links">
    <button onclick={() => app.go('/ui/exam-plan')}>{app.t('home.links.examPlan')}</button>
    {#if data.Cards.some((card) => card.Kind === 'grammar')}<button onclick={() => app.go('/ui/grammar')}>{app.t('home.links.grammar')}</button>{/if}
    {#if data.Cards.some((card) => card.Kind === 'onyomi')}<button onclick={() => app.go('/ui/onyomi')}>{app.t('onyomi.title')}</button>{/if}
    {#if data.ReminderConfigured}<button onclick={() => app.go('/ui/reminder')}>{app.t('home.links.reminder')}</button>{/if}
    {#if data.AgentsConfigured}<button onclick={() => app.go('/ui/agents')}>{app.t('home.links.agents')}</button>{/if}
    {#if data.IsAdmin}<button onclick={() => app.go('/ui/admin')}>{app.t('home.links.admin')}</button>{/if}
    <button onclick={() => app.go('/ui/about')}>{app.t('home.links.about')}</button>
  </nav>
</details>
