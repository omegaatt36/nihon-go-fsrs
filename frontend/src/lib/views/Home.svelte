<script lang="ts">
  import { app } from '../controller.svelte';
  import type { HomeData, Kind } from '../models';
  import { KINDS } from '../settings';
  import { lessonRange, pickTrack } from '../tracks';

  let { data }: { data: HomeData } = $props();

  // A glyph from the very thing being drilled stands in for an icon.
  const BADGE: Record<Kind, string> = { kana: 'あ', vocab: '語', verb: '動', adjective: '形', particle: 'は', cloze: '文', sentence: '句', grammar: '法', order: '序', counter: '数' };
  const percent = (have: number, total: number) => (total ? Math.round((have / total) * 100) : 0);

  const reviewKinds = $derived(new Set<Kind>(app.prefs.reviewKinds));
  const dueByKind = $derived(data.Cards.filter((card) => card.Due.Show && card.Due.Count > 0));
  const reviewDue = $derived(dueByKind.filter((card) => reviewKinds.has(card.Kind)).reduce((sum, card) => sum + card.Due.Count, 0));
  const tracks = $derived(data.Tracks ?? []);
  const track = $derived(pickTrack(tracks, app.prefs.focus, data.DefaultTrack));

  function toggleReview(kind: Kind): void {
    const next = new Set(reviewKinds);
    if (!next.delete(kind)) next.add(kind);
    app.setPrefs({ reviewKinds: KINDS.filter((k) => next.has(k)) });
  }

  function deviceZone(event: MouseEvent): void {
    const input = (event.currentTarget as HTMLElement).closest('form')?.querySelector<HTMLInputElement>('[name=timezone]');
    if (input) input.value = Intl.DateTimeFormat().resolvedOptions().timeZone;
  }
</script>

<header class="home-head">
  <h1 class="brand">nihon<span>-go</span></h1>
  {#if data.Streak.Show && data.Streak.Count > 0}<span class="chip streak" title="連續練習天數">🔥 {data.Streak.Count} 天</span>{/if}
</header>

{#if data.DueAvailable}
  <section class="hero card">
    <p class="hero-count"><strong>{reviewDue}</strong> 題待複習</p>
    <p class="hint">趁記憶還沒淡掉，先複習再學新的。</p>
    <button class="btn primary block" disabled={app.pending || reviewDue === 0} onclick={() => app.startReview()}>開始今日複習</button>
    {#if dueByKind.length > 1}
      <details class="review-scope">
        <summary>複習範圍</summary>
        <div class="review-filter" role="group" aria-label="複習範圍">
          {#each dueByKind as card}
            <button class="chip" class:off={!reviewKinds.has(card.Kind)} aria-pressed={reviewKinds.has(card.Kind)} onclick={() => toggleReview(card.Kind)}>{card.Title} {card.Due.Count}</button>
          {/each}
        </div>
        <p class="hint">點選項目可從今日複習中排除，進度不會被清除。</p>
      </details>
    {/if}
  </section>
{:else if data.LearningState === 'completed'}
  <p class="day-note">今天已練習 {data.TodayAnswers} 題，沒有待複習項目。</p>
{:else if data.LearningState === 'unavailable'}
  <section class="hero card calm">
    <p class="hero-count">暫時無法取得學習進度</p>
    <p class="hint">請重新載入後再試。</p>
    <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/home')}>重新載入</button>
  </section>
{/if}

{#if track}
  <section class="focus" aria-labelledby="focus-title">
    <h2 class="section-title" id="focus-title">訓練主題</h2>
    {#if tracks.length > 1}
      <div class="track-picker" role="group" aria-label="選擇訓練主題">
        {#each tracks as t}
          <button aria-pressed={t.ID === track.ID} disabled={app.pending} onclick={() => app.setPrefs({ focus: t.ID })}>{t.Short}</button>
        {/each}
      </div>
    {/if}

    <article class="card track">
      {#if track.Words}
        {@const w = track.Words}
        {#if w.Learned === w.Total}
          <p class="hero-count">{track.Title}都已熟練</p>
          <p class="hint">接下來靠今日複習維持記憶就好，也可以換下一個主題。</p>
        {:else}
          <div class="plan-head">
            <strong>{track.Title}</strong>
            <span>熟練 {w.Learned} / {w.Total}</span>
          </div>
          <div class="bar" role="progressbar" aria-label="{track.Title}熟練" aria-valuemin="0" aria-valuemax={w.Total} aria-valuenow={w.Learned}>
            <span style:width="{percent(w.Learned, w.Total)}%"></span>
          </div>
          <p class="hint">學習中 {w.Learning} 字，還沒學 {w.Unseen} 字。{#if w.DaysLeft > 0}照每天的新項目上限，大約 {w.DaysLeft} 天能全部學過一輪。{/if}</p>
          <button class="btn primary block" disabled={app.pending} onclick={() => app.startWordPath(w.Set)}>繼續學 {w.Label} 單字</button>
        {/if}
      {:else if track.Course}
        {@const c = track.Course}
        <div class="plan-head">
          <strong>第 {c.CurrentLesson} 課{#if c.LessonTitle && c.LessonTitle !== `第 ${c.CurrentLesson} 課`}　{c.LessonTitle}{/if}</strong>
          <span>共 {c.Lessons} 課</span>
        </div>
        <p class="track-book muted">{track.Title}</p>
        {#if c.LessonTotal > 0}
          <div class="bar" role="progressbar" aria-label="第 {c.CurrentLesson} 課單字熟練" aria-valuemin="0" aria-valuemax={c.LessonTotal} aria-valuenow={c.LessonLearned}>
            <span style:width="{percent(c.LessonLearned, c.LessonTotal)}%"></span>
          </div>
          <p class="hint">這一課可練習的 {c.LessonTotal} 字裡，熟練 {c.LessonLearned} 字、學習中 {c.LessonLearning} 字。整本熟練 {c.Learned} / {c.Total}。</p>
          <div class="actions">
            <button class="btn primary block" disabled={app.pending} onclick={() => app.startCourse(c.ID, c.CurrentLesson, true)}>練習第 {c.CurrentLesson} 課單字</button>
            {#if c.CurrentLesson > 1}<button class="btn block" disabled={app.pending} onclick={() => app.startCourse(c.ID, c.CurrentLesson)}>第 {lessonRange(c.CurrentLesson)} 課一起複習</button>{/if}
          </div>
        {:else}
          <p class="hint">這一課的字都不在內建單字表裡，暫時沒有題目。整本熟練 {c.Learned} / {c.Total}。</p>
          {#if c.CurrentLesson > 1}<button class="btn block" disabled={app.pending} onclick={() => app.startCourse(c.ID, c.CurrentLesson)}>第 {lessonRange(c.CurrentLesson)} 課一起複習</button>{/if}
        {/if}
        <button class="text-link" disabled={app.pending} onclick={() => app.go(`/ui/course?id=${c.ID}`)}>看課文、例句與換課</button>
      {/if}

      {#if data.PlanAvailable && data.Plan}
        {@const plan = data.Plan}
        <p class="today-line">今日新項目 {plan.Introduced} / {Math.max(plan.NewLimit, plan.Introduced)}</p>
      {/if}
    </article>

    {#if data.LearningState === 'new'}
      <p class="hint">還不熟假名的話，可以先到下方「更多練習與工具」練五十音。</p>
    {/if}
  </section>
{/if}

<nav class="tiles">
  <button class="tile" disabled={app.pending} onclick={() => app.go('/ui/review')}><span aria-hidden="true">🎯</span>弱點</button>
  <button class="tile" disabled={app.pending} onclick={() => app.go('/ui/stats')}><span aria-hidden="true">📊</span>統計</button>
  <button class="tile" disabled={app.pending} onclick={() => app.go('/ui/browse')}><span aria-hidden="true">📚</span>詞庫</button>
  <button class="tile" disabled={app.pending} onclick={() => app.go('/ui/preferences')}><span aria-hidden="true">⚙</span>設定</button>
</nav>

<details class="card more" open={!track}>
  <summary>更多練習與工具</summary>

  <div class="drills">
    {#each data.Cards as card}
      <article class="drill">
        <button class="drill-main" disabled={app.pending} onclick={() => app.startDrill(card.Kind)}>
          <span class="badge" lang="ja" aria-hidden="true">{BADGE[card.Kind]}</span>
          <span class="drill-body">
            <strong>{card.Title}</strong>
            {#if card.Coverage.Show}
              <span class="bar thin" aria-hidden="true"><span style:width="{percent(card.Coverage.Have, card.Coverage.Total)}%"></span></span>
              <small class="muted">熟練 {card.Coverage.Have} / {card.Coverage.Total}</small>
            {/if}
          </span>
          {#if card.Due.Show && card.Due.Count > 0}<span class="chip due">{card.Due.Count} 待複習</span>{/if}
        </button>
        <button class="drill-gear" aria-label="{card.Title}設定" disabled={app.pending} onclick={() => app.go(`/ui/params?kind=${card.Kind}`)}>⚙</button>
      </article>
    {/each}
  </div>

  <div class="more-tools">
    <button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/reading')}>日文閱讀</button>
    {#if data.CoursesAvailable}<button class="btn block" disabled={app.pending} onclick={() => app.go('/ui/courses')}>管理課本</button>{/if}
    {#if data.LiveAvailable}<button class="btn block" onclick={() => app.go('/ui/live')}>🎙 AI 對話練習</button>{/if}
  </div>

  {#if data.PlanAvailable && data.Plan}
    {@const plan = data.Plan}
    <details>
      <summary>調整每日計畫</summary>
      <form onsubmit={(event) => app.submitForm(event, '/ui/daily-plan')}>
        <label class="field">每天新項目上限<input type="number" inputmode="numeric" name="new_limit" min="0" max="100" value={plan.NewLimit} required /></label>
        <label class="field">時區<input name="timezone" value={plan.Timezone} required /></label>
        <button type="button" class="btn block" onclick={deviceZone}>使用裝置時區</button>
        <button class="btn primary block" disabled={app.pending}>儲存計畫</button>
      </form>
    </details>
  {/if}

  <nav class="links">
    <button onclick={() => app.go('/ui/exam-plan')}>JLPT 考試計畫</button>
    {#if data.ReminderConfigured}<button onclick={() => app.go('/ui/reminder')}>提醒設定</button>{/if}
    {#if data.IsAdmin}<button onclick={() => app.go('/ui/admin')}>管理</button>{/if}
  </nav>
</details>
