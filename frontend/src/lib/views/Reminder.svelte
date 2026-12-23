<script lang="ts">
  import { app } from '../controller.svelte';
  import { deviceTimezone } from '../auth';
  import type { ReminderData } from '../models';
  import { pushSupported } from '../push';

  let { data }: { data: ReminderData } = $props();

  const nowhere = $derived(data.Enabled && !(data.HasTelegram && data.Telegram) && data.PushDevices === 0);

  function deviceZone(event: MouseEvent): void {
    const input = (event.currentTarget as HTMLElement).closest('form')?.querySelector<HTMLInputElement>('[name=timezone]');
    if (input) input.value = deviceTimezone();
  }
</script>

<h2>{app.t('reminder.title')}</h2>
{#if data.Error}<p class="notice bad" role="alert">{data.Error}</p>{/if}
{#if data.Notice}<p class="notice good" role="status">{data.Notice}</p>{/if}
{#if data.Saved}<p class="notice good" role="status">{app.t('reminder.saved')}</p>{/if}

<form class="card" onsubmit={(event) => app.submitForm(event, '/ui/reminder')}>
  <label class="toggle">
    <span>{app.t('reminder.enabled')}</span>
    <input type="checkbox" name="enabled" checked={data.Enabled} />
  </label>
  <label class="field">{app.t('reminder.time')}<input type="time" name="time" value={data.Time || '05:30'} required /></label>
  <label class="field">{app.t('reminder.timezone')}<input name="timezone" value={data.Timezone || deviceTimezone()} required /></label>
  <button type="button" class="btn block" onclick={deviceZone}>{app.t('reminder.useDeviceZone')}</button>
  {#if data.HasTelegram}
    <label class="toggle">
      <span>{app.t('reminder.telegram')}</span>
      <input type="checkbox" name="telegram" checked={data.Telegram} />
    </label>
  {/if}
  <button class="btn primary block" disabled={app.pending}>{app.t('reminder.save')}</button>
</form>
{#if nowhere}<p class="notice" role="status">{app.t(data.HasTelegram ? 'reminder.nowhereTelegram' : 'reminder.nowhere')}</p>{/if}

{#if data.PushKey && !app.inTelegram}
  <section class="card">
    <h3>{app.t('reminder.push.title')}</h3>
    {#if data.PushOn}
      <p class="hint">{app.t(data.Enabled ? 'reminder.push.on' : 'reminder.push.onButDisabled')}</p>
      <button class="btn block" disabled={app.pending} onclick={() => app.testPush()}>{app.t('reminder.push.test')}</button>
      <button class="btn block" disabled={app.pending} onclick={() => app.turnOffPush()}>{app.t('reminder.push.turnOff')}</button>
    {:else if pushSupported()}
      <p class="hint">{app.t('reminder.push.hint')}</p>
      <button class="btn block" disabled={app.pending} onclick={() => app.turnOnPush(data.PushKey)}>{app.t('reminder.push.turnOn')}</button>
    {:else}
      <p class="hint">{app.t('reminder.push.unsupported')}</p>
    {/if}
  </section>
{/if}
<p class="hint">{app.t('reminder.hint')}</p>
