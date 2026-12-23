<script lang="ts">
  import { app } from '../controller.svelte';
  import Choice from '../components/Choice.svelte';
  import { LOCALE_NAMES, type LocalePref, detectLocale, normalizeLocalePref } from '../i18n';
  import type { Kind, PreferencesData } from '../models';
  import { KINDS } from '../settings';

  let { data }: { data: PreferencesData } = $props();
  const drills = $derived<readonly Kind[]>(data?.Drills?.length ? data.Drills : KINDS);

  const lengths = $derived<[string, string][]>([
    ['10', app.t('prefs.length.10')],
    ['20', app.t('prefs.length.20')],
    ['0', app.t('prefs.length.0')],
  ]);
  const detectedLocale = $derived(detectLocale('', app.telegramLang));
  const locales = $derived<[string, string][]>([
    ['', app.t('prefs.language.auto', { detected: LOCALE_NAMES[detectedLocale] })],
    ['en', LOCALE_NAMES.en],
    ['zh-TW', LOCALE_NAMES['zh-TW']],
  ]);
  let length = $state(String(app.prefs.sessionLength));
  let locale = $state<string>(app.prefs.locale);
  let resetKind = $state<Kind>(KINDS[0]);
  $effect(() => { if (!drills.includes(resetKind)) resetKind = drills[0]; });

  $effect(() => { length = String(app.prefs.sessionLength); });
  $effect(() => { locale = app.prefs.locale; });
</script>

<h2>{app.t('prefs.title')}</h2>

<Choice
  legend={app.t('prefs.language')}
  options={locales}
  bind:value={locale}
  onchange={() => app.setPrefs({ locale: normalizeLocalePref(locale) as LocalePref })}
/>

<label class="card toggle">
  <span>
    {app.t('prefs.autoAudio')}
    <small class="muted">{app.t('prefs.autoAudioHint')}</small>
  </span>
  <input type="checkbox" checked={app.prefs.autoAudio} onchange={(event) => app.setPrefs({ autoAudio: event.currentTarget.checked })} />
</label>
<label class="card toggle">
  <span>
    {app.t('prefs.autoNext')}
    <small class="muted">{app.t('prefs.autoNextHint')}</small>
  </span>
  <input type="checkbox" checked={app.prefs.autoNext} onchange={(event) => app.setPrefs({ autoNext: event.currentTarget.checked })} />
</label>

<Choice legend={app.t('prefs.sessionLength')} options={lengths} bind:value={length} onchange={() => app.setPrefs({ sessionLength: Number(length) })} />

<section class="card reset">
  <h3>{app.t('prefs.resetTitle')}</h3>
  <p class="muted small">{app.t('prefs.resetHint')}</p>
  <label class="field">{app.t('prefs.resetDrill')}
    <select bind:value={resetKind}>
      {#each drills as kind}<option value={kind}>{app.kindTitle(kind)}</option>{/each}
    </select>
  </label>
  <button class="btn danger block" disabled={app.pending} onclick={() => app.resetProgress(resetKind)}>{app.t('prefs.resetButton', { drill: app.kindTitle(resetKind) })}</button>
</section>

<section class="card account">
  <button class="btn block" onclick={() => app.go('/ui/devices')}>{app.t('prefs.devices')}</button>
  <p class="muted small">{app.t('prefs.switchHint')}</p>
  <button class="btn block" onclick={() => app.switchAccount()}>{app.t('prefs.switchAccount')}</button>
</section>
