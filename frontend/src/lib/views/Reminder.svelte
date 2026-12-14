<script lang="ts">
  import { app } from '../controller.svelte';
  import { deviceTimezone } from '../auth';
  import type { ReminderData } from '../models';

  let { data }: { data: ReminderData } = $props();

  function deviceZone(event: MouseEvent): void {
    const input = (event.currentTarget as HTMLElement).closest('form')?.querySelector<HTMLInputElement>('[name=timezone]');
    if (input) input.value = deviceTimezone();
  }
</script>

<h2>{app.t('reminder.title')}</h2>
{#if data.Error}<p class="notice bad" role="alert">{data.Error}</p>{/if}
{#if data.Saved}<p class="notice good" role="status">{app.t('reminder.saved')}</p>{/if}

<form class="card" onsubmit={(event) => app.submitForm(event, '/ui/reminder')}>
  <label class="toggle">
    <span>{app.t('reminder.enabled')}</span>
    <input type="checkbox" name="enabled" checked={data.Enabled} />
  </label>
  <label class="field">{app.t('reminder.time')}<input type="time" name="time" value={data.Time || '05:30'} required /></label>
  <label class="field">{app.t('reminder.timezone')}<input name="timezone" value={data.Timezone || deviceTimezone()} required /></label>
  <button type="button" class="btn block" onclick={deviceZone}>{app.t('reminder.useDeviceZone')}</button>
  <button class="btn primary block" disabled={app.pending}>{app.t('reminder.save')}</button>
</form>
<p class="hint">{app.t('reminder.hint')}</p>
