<script lang="ts">
  import { app } from '../controller.svelte';
  import type { ReminderData } from '../models';

  let { data }: { data: ReminderData } = $props();

  function deviceZone(event: MouseEvent): void {
    const input = (event.currentTarget as HTMLElement).closest('form')?.querySelector<HTMLInputElement>('[name=timezone]');
    if (input) input.value = Intl.DateTimeFormat().resolvedOptions().timeZone;
  }
</script>

<h2>提醒設定</h2>
{#if data.Error}<p class="notice bad" role="alert">{data.Error}</p>{/if}
{#if data.Saved}<p class="notice good" role="status">設定已儲存。</p>{/if}

<form class="card" onsubmit={(event) => app.submitForm(event, '/ui/reminder')}>
  <label class="toggle">
    <span>接收每日提醒</span>
    <input type="checkbox" name="enabled" checked={data.Enabled} />
  </label>
  <label class="field">時間<input type="time" name="time" value={data.Time || '05:30'} required /></label>
  <label class="field">時區<input name="timezone" value={data.Timezone || 'Asia/Taipei'} required /></label>
  <button type="button" class="btn block" onclick={deviceZone}>使用裝置時區</button>
  <button class="btn primary block" disabled={app.pending}>儲存</button>
</form>
<p class="hint">每天會在你設定的當地時間傳送複習提醒。</p>
