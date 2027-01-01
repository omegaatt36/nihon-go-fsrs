<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { app } from './controller.svelte';
  import { htmlLang } from './i18n';
  import Icon from './components/Icon.svelte';
  import About from './views/About.svelte';
  import Admin from './views/Admin.svelte';
  import Browse from './views/Browse.svelte';
  import BrowseItem from './views/BrowseItem.svelte';
  import Course from './views/Course.svelte';
  import Courses from './views/Courses.svelte';
  import CourseWord from './views/CourseWord.svelte';
  import Devices from './views/Devices.svelte';
  import ExamPlan from './views/ExamPlan.svelte';
  import GrammarList from './views/GrammarList.svelte';
  import OnyomiRules from './views/OnyomiRules.svelte';
  import MockExam from './views/MockExam.svelte';
  import MockResult from './views/MockResult.svelte';
  import Home from './views/Home.svelte';
  import Live from './views/Live.svelte';
  import Login from './views/Login.svelte';
  import Params from './views/Params.svelte';
  import Preferences from './views/Preferences.svelte';
  import Quiz from './views/Quiz.svelte';
  import Reminder from './views/Reminder.svelte';
  import Agents from './views/Agents.svelte';
  import Review from './views/Review.svelte';
  import RolePlay from './views/RolePlay.svelte';
  import Reading from './views/Reading.svelte';
  import Shadow from './views/Shadow.svelte';
  import Stats from './views/Stats.svelte';
  import Summary from './views/Summary.svelte';
  import './style.css';

  const screen = $derived(app.screen);
  const limit = $derived(app.roundBarLimit);
  const hasBack = $derived(!['home', 'login', 'loading', 'boot_error', 'restricted', 'question', 'result', 'summary'].includes(screen.view));

  let target: HTMLElement;

  onMount(() => app.mount());

  $effect(() => {
    document.documentElement.lang = htmlLang(app.locale);
    if (app.config) document.title = app.t('app.title');
  });

  $effect(() => {
    void screen;
    void tick().then(() => {
      if (!target.contains(document.activeElement)) target.focus({ preventScroll: true });
    });
  });
</script>

{#if app.pending}<div class="net-indicator" role="status" aria-label={app.t('app.loadingAria')}></div>{/if}

<main aria-busy={app.pending}>
  {#if app.inDrill}
    <div class="roundbar">
      <button class="icon" aria-label={app.t('app.round.endAria')} onclick={() => app.back()}><Icon name="close" /></button>
      {#if limit}
        <div class="bar" role="progressbar" aria-label={app.t('app.round.progressAria')} aria-valuemin="0" aria-valuemax={limit} aria-valuenow={app.tally.total}>
          <span style:width="{Math.min(100, (app.tally.total / limit) * 100)}%"></span>
        </div>
      {:else}<span class="spacer"></span>{/if}
      <span class="count">{app.tally.total}{limit ? ` / ${limit}` : ''}</span>
      {#if app.tally.streak > 1}<span class="chip streak" title={app.t('app.round.streakTitle')}><Icon name="streak" /> {app.tally.streak}</span>{/if}
    </div>
  {:else if hasBack && !app.nativeBack}
      <button class="btn ghost back" disabled={app.pending} onclick={() => app.back()}><Icon name="back" /> {screen.view === 'course_word' ? app.t('app.back.review') : screen.view === 'browse_item' ? (app.detailReturn.startsWith('/ui/reading') ? app.t('app.back.article') : app.t('app.back.browse')) : screen.view === 'reading' && screen.data.Article ? app.t('app.back.articles') : screen.view === 'about' && !app.loggedIn ? app.t('login.submit') : app.t('app.back.home')}</button>
  {/if}

  {#if app.loggedIn && (['params', 'preferences'].includes(screen.view) || (screen.view === 'home' && app.preferenceStatus === 'failed'))}
    <p class="hint" role="status" aria-live="polite">
      {#if app.preferenceStatus === 'saving'}{app.t('app.prefs.saving')}
      {:else if app.preferenceStatus === 'saved'}{app.t('app.prefs.saved')}
      {:else if app.preferenceStatus === 'failed'}{app.t('app.prefs.failed')} <button class="btn ghost" onclick={app.retryPreferences}>{app.t('app.prefs.retrySync')}</button>
      {:else}{app.t('app.prefs.local')}{/if}
    </p>
  {/if}

  {#if app.error}
    <div class="toast" role="alert">
      <span>{app.error}</span>
      <button class="icon" aria-label={app.t('app.close')} onclick={() => (app.error = '')}><Icon name="close" /></button>
    </div>
  {/if}

  <div class="screen" tabindex="-1" bind:this={target}>
    {#if screen.view === 'loading'}
      <p class="center muted loading">{app.t('app.loading')}</p>
    {:else if screen.view === 'restricted'}
      <section class="center">
        <p class="notice" role="status">{screen.message}</p>
        <button class="btn primary" onclick={() => app.back()}>{app.t('app.goHome')}</button>
      </section>
    {:else if screen.view === 'boot_error'}
      <section class="center">
        <p>{app.t('app.bootError')}</p>
        <button class="btn primary" onclick={() => app.boot()}>{app.t('app.retry')}</button>
      </section>
    {:else if screen.view === 'login'}<Login />
    {:else if screen.view === 'home'}<Home data={screen.data} />
    {:else if screen.view === 'params'}<Params data={screen.data} />
    {:else if screen.view === 'preferences'}<Preferences data={screen.data} />
    {:else if screen.view === 'question' || screen.view === 'result'}<Quiz {screen} />
    {:else if screen.view === 'summary'}<Summary data={screen.data} />
    {:else if screen.view === 'unavailable'}
      {@const more = screen.reason === 'plan' ? screen.data.More : 0}
      <section class="center">
        <h2>{app.t(`app.unavailable.${screen.reason}.title`)}</h2>
        {#if screen.reason === 'plan' && more}
          <p>{app.t(screen.data.Paused ? 'app.unavailable.plan.bodyPaused' : 'app.unavailable.plan.bodyMore')}</p>
          <button class="btn block primary" disabled={app.pending} onclick={() => app.learnMoreToday()}>{app.t('home.plan.more', { count: more })}</button>
        {:else}
          <p>{app.t(`app.unavailable.${screen.reason}.body`)}</p>
        {/if}
        <button class="btn" class:block={more} class:primary={!more} disabled={app.pending} onclick={() => app.go('/ui/home')}>{app.t('app.goHome')}</button>
      </section>
    {:else if screen.view === 'stats'}<Stats data={screen.data} />
    {:else if screen.view === 'review'}<Review data={screen.data} />
    {:else if screen.view === 'reading'}<Reading data={screen.data} />
    {:else if screen.view === 'shadow'}{#key screen.data}<Shadow data={screen.data} />{/key}
    {:else if screen.view === 'browse'}<Browse data={screen.data} />
    {:else if screen.view === 'browse_item'}<BrowseItem data={screen.data} />
    {:else if screen.view === 'course_word'}<CourseWord data={screen.data} />
    {:else if screen.view === 'exam_plan'}<ExamPlan data={screen.data} />
    {:else if screen.view === 'grammar_list'}<GrammarList data={screen.data} />
    {:else if screen.view === 'onyomi_rules'}<OnyomiRules data={screen.data} />
    {:else if screen.view === 'mock'}{#key screen.data.Token}<MockExam data={screen.data} />{/key}
    {:else if screen.view === 'mock_result'}<MockResult data={screen.data} />
    {:else if screen.view === 'courses'}<Courses data={screen.data} />
    {:else if screen.view === 'course'}<Course data={screen.data} />
    {:else if screen.view === 'reminder'}<Reminder data={screen.data} />
    {:else if screen.view === 'agents'}<Agents data={screen.data} />
    {:else if screen.view === 'devices'}<Devices data={screen.data} />
    {:else if screen.view === 'admin'}<Admin data={screen.data} />
    {:else if screen.view === 'about'}<About data={screen.data} />
    {:else if screen.view === 'live'}<Live data={screen.data} />
    {:else if screen.view === 'role_play'}<RolePlay data={screen.data} />
    {:else}
      <section class="center">
        <h2>{app.t('app.notFound')}</h2>
        <button class="btn primary" onclick={() => app.go('/ui/home')}>{app.t('app.goHome')}</button>
      </section>
    {/if}
  </div>
</main>
