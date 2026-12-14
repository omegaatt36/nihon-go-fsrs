<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { app } from './controller.svelte';
  import Admin from './views/Admin.svelte';
  import Browse from './views/Browse.svelte';
  import BrowseItem from './views/BrowseItem.svelte';
  import Course from './views/Course.svelte';
  import Courses from './views/Courses.svelte';
  import ExamPlan from './views/ExamPlan.svelte';
  import Home from './views/Home.svelte';
  import Live from './views/Live.svelte';
  import Login from './views/Login.svelte';
  import Params from './views/Params.svelte';
  import Preferences from './views/Preferences.svelte';
  import Quiz from './views/Quiz.svelte';
  import Reminder from './views/Reminder.svelte';
  import Review from './views/Review.svelte';
  import Reading from './views/Reading.svelte';
  import Stats from './views/Stats.svelte';
  import Summary from './views/Summary.svelte';
  import './style.css';

  const screen = $derived(app.screen);
  const limit = $derived(app.roundLimit);
  // Pages that own their navigation (home, login, a round, the summary) show no back link.
  const hasBack = $derived(!['home', 'login', 'loading', 'boot_error', 'question', 'result', 'summary'].includes(screen.view));

  const UNAVAILABLE = {
    due: { title: '今日複習', body: '目前沒有需要複習的項目。' },
    vocab: { title: '單字練習', body: '目前沒有可練習的單字。' },
    plan: { title: '今日新項目已達上限', body: '這個練習還沒有學過的內容，明天會再開放新項目。也可以在首頁調整每日計畫。' },
  };

  let target: HTMLElement;

  onMount(() => app.mount());

  // A screen change moves focus to the new screen unless one of its controls already took it.
  $effect(() => {
    void screen;
    void tick().then(() => {
      if (!target.contains(document.activeElement)) target.focus({ preventScroll: true });
    });
  });
</script>

{#if app.pending}<div class="net-indicator" role="status" aria-label="載入中"></div>{/if}

<main aria-busy={app.pending}>
  {#if app.inDrill}
    <div class="roundbar">
      <button class="icon" aria-label="結束本回合" onclick={() => app.back()}>✕</button>
      {#if limit}
        <div class="bar" role="progressbar" aria-label="本回合進度" aria-valuemin="0" aria-valuemax={limit} aria-valuenow={app.tally.total}>
          <span style:width="{Math.min(100, (app.tally.total / limit) * 100)}%"></span>
        </div>
      {:else}<span class="spacer"></span>{/if}
      <span class="count">{app.tally.total}{limit ? ` / ${limit}` : ''}</span>
      {#if app.tally.streak > 1}<span class="chip streak" title="連對">🔥 {app.tally.streak}</span>{/if}
    </div>
  {:else if hasBack}
      <button class="btn ghost back" disabled={app.pending} onclick={() => app.back()}>← {screen.view === 'browse_item' ? (app.detailReturn.startsWith('/ui/reading') ? '文章' : '詞庫') : screen.view === 'reading' && screen.data.Article ? '文章列表' : '首頁'}</button>
  {/if}

  {#if app.loggedIn && ['home', 'params', 'preferences'].includes(screen.view)}
    <p class="hint" role="status" aria-live="polite">
      {#if app.preferenceStatus === 'saving'}設定儲存中…
      {:else if app.preferenceStatus === 'saved'}設定已儲存至帳號
      {:else if app.preferenceStatus === 'failed'}設定僅存於此裝置，尚未同步。 <button class="btn ghost" onclick={app.retryPreferences}>重試同步</button>
      {:else}設定僅存於此裝置{/if}
    </p>
  {/if}

  {#if app.error}
    <div class="toast" role="alert">
      <span>{app.error}</span>
      <button class="icon" aria-label="關閉" onclick={() => (app.error = '')}>×</button>
    </div>
  {/if}

  <div class="screen" tabindex="-1" bind:this={target}>
    {#if screen.view === 'loading'}
      <p class="center muted loading">載入中…</p>
    {:else if screen.view === 'boot_error'}
      <section class="center">
        <p>無法載入應用程式。</p>
        <button class="btn primary" onclick={() => app.boot()}>重試</button>
      </section>
    {:else if screen.view === 'login'}<Login />
    {:else if screen.view === 'home'}<Home data={screen.data} />
    {:else if screen.view === 'params'}<Params data={screen.data} />
    {:else if screen.view === 'preferences'}<Preferences />
    {:else if screen.view === 'question' || screen.view === 'result'}<Quiz {screen} />
    {:else if screen.view === 'summary'}<Summary data={screen.data} />
    {:else if screen.view === 'unavailable'}
      <section class="center">
        <h2>{UNAVAILABLE[screen.reason].title}</h2>
        <p>{UNAVAILABLE[screen.reason].body}</p>
        <button class="btn primary" onclick={() => app.go('/ui/home')}>回首頁</button>
      </section>
    {:else if screen.view === 'stats'}<Stats data={screen.data} />
    {:else if screen.view === 'review'}<Review data={screen.data} />
    {:else if screen.view === 'reading'}<Reading data={screen.data} />
    {:else if screen.view === 'browse'}<Browse data={screen.data} />
    {:else if screen.view === 'browse_item'}<BrowseItem data={screen.data} />
    {:else if screen.view === 'exam_plan'}<ExamPlan data={screen.data} />
    {:else if screen.view === 'courses'}<Courses data={screen.data} />
    {:else if screen.view === 'course'}<Course data={screen.data} />
    {:else if screen.view === 'reminder'}<Reminder data={screen.data} />
    {:else if screen.view === 'admin'}<Admin data={screen.data} />
    {:else if screen.view === 'live'}<Live />
    {:else}
      <section class="center">
        <h2>找不到頁面</h2>
        <button class="btn primary" onclick={() => app.go('/ui/home')}>回首頁</button>
      </section>
    {/if}
  </div>
</main>
