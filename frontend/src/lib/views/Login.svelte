<script lang="ts">
  import Brand from '../components/Brand.svelte';
  import { app } from '../controller.svelte';
  import { LOCALE_NAMES, SUPPORTED_LOCALES } from '../i18n';

  let code = $state('');

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    if (code.trim()) void app.signInWithCode(code.trim());
  }

  function openAbout(event: MouseEvent): void {
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    void app.go('/ui/about');
  }
</script>

<section class="login">
  <Brand />
  <div class="login-lang" role="group" aria-label={app.t('login.languageAria')}>
    {#each SUPPORTED_LOCALES as loc}
      <button type="button" class="chip" aria-pressed={app.locale === loc} onclick={() => app.setPrefs({ locale: loc })}>{LOCALE_NAMES[loc]}</button>
    {/each}
  </div>
  <p class="muted center">{app.t('login.subtitle')}</p>
  {#if app.joinOutcome}
    <p class="notice" class:good={app.joinOutcome === 'login.join.requested'} class:bad={app.joinOutcome === 'login.join.declined'} role="status">{app.t(app.joinOutcome)}</p>
  {/if}
  {#if app.config?.LocalSignIn}
    <button class="btn primary block" disabled={app.pending} onclick={() => app.signInLocally()}>{app.t('login.localButton')}</button>
    <p class="hint center">{app.t('login.localNote')}</p>
  {/if}
  {#if app.config?.ExternalSignIn && !app.inTelegram}
    <button class="btn block" class:primary={!app.config.LocalSignIn} disabled={app.pending} onclick={() => app.openProvider('sign-in')}>{app.t('login.externalButton', { provider: app.config.ExternalSignIn })}</button>
    {#if app.config.JoinRequests}
      <button class="btn block" disabled={app.pending} onclick={() => app.openProvider('join')}>{app.t('login.join.button', { provider: app.config.ExternalSignIn })}</button>
      <p class="hint center">{app.t('login.join.note')}</p>
    {:else}
      <p class="hint center">{app.t('login.externalNote')}</p>
    {/if}
  {/if}
  {#if app.config?.CodeSignIn}
    <form class="card" onsubmit={submit}>
      <label class="field">{app.t('login.otpLabel')}
        <input class="code" bind:value={code} autocomplete="one-time-code" autocapitalize="characters" spellcheck="false" placeholder="XXXX-XXXX" required />
      </label>
      <p class="hint">{app.t('login.otpDevice')}{#if app.config?.BotSignIn}{app.t('login.otpBot')}{/if}</p>
      {#if app.config?.DevMode}<p class="hint">{app.t('login.otpDevHint')}</p>{/if}
      <button class="btn primary block" disabled={app.pending}>{app.t('login.submit')}</button>
    </form>
  {/if}
  {#if !app.config?.LocalSignIn && !app.config?.CodeSignIn && !app.config?.ExternalSignIn && !app.config?.AllowGuest}
    <p class="notice bad" role="alert">{app.t('login.noMethod')}</p>
  {/if}
  {#if app.config?.AllowGuest && !app.config?.LocalSignIn}
    <button class="btn block" disabled={app.pending} onclick={() => app.signInAsGuest()}>{app.t('login.guestButton')}</button>
    <p class="hint center">{app.t('login.guestNote')}</p>
  {/if}
  {#if app.canResume}<button class="btn ghost block" onclick={() => app.resumeAccount()}>{app.t('login.resume')}</button>{/if}
  <p class="center"><a href="/ui/about" onclick={openAbout}>{app.t('about.title')}</a></p>
</section>
