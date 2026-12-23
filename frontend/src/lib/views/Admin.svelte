<script lang="ts">
  import { app } from '../controller.svelte';
  import type { AdminData, Cycle } from '../models';

  let { data }: { data: AdminData } = $props();

  const summary = (c: Cycle) =>
    app.t('admin.cycleSummary', {
      scanned: c.Scanned,
      sent: c.Sent,
      failed: c.Failed,
      dedup: c.SkippedDedup,
      silent: c.SkippedSilent,
      optedOut: c.SkippedOptedOut,
      waiting: c.SkippedWaiting,
      errored: c.SkippedErrored,
    });
  const reasons = $derived<Record<string, string>>({
    already_sent: app.t('admin.reason.already_sent'),
    nothing_due: app.t('admin.reason.nothing_due'),
    disabled: app.t('admin.reason.disabled'),
    no_channel: app.t('admin.reason.no_channel'),
  });
</script>

<h2>{app.t('admin.title')}</h2>
{#if !data.RemindersConfigured}<p class="notice">{app.t('admin.notConfigured')}</p>{/if}
{#if data.StatusError || data.TriggerError}<p class="notice bad" role="alert">{data.StatusError || data.TriggerError}</p>{/if}

{#if data.Triggered}<section class="card"><h3>{app.t('admin.triggeredTitle')}</h3><p>{summary(data.Triggered)}</p></section>{/if}
{#if data.SendResult}
  <p class="notice" role="status">{app.t('admin.sendResult', { userId: data.SendResult.UserID, status: data.SendResult.Sent ? app.t('admin.sendSent') : (reasons[data.SendResult.Reason] ?? app.t('admin.reason.failed')) })}</p>
{/if}
{#if data.HasLast && data.Last}<section class="card"><h3>{app.t('admin.lastTitle')}</h3><p class="small">{data.Last.At}</p><p>{summary(data.Last)}</p></section>{/if}

{#if data.RemindersConfigured}
  <button class="btn primary block" disabled={app.pending} onclick={() => app.post('/ui/admin/remind')}>{app.t('admin.sendNow')}</button>
  {#each data.Users ?? [] as user}
    <section class="card">
      <h3>{app.t('admin.userHeading', { userId: user.UserID })}</h3>
      <p>{user.RemindedToday ? app.t('admin.remindedToday') : app.t('admin.waitingToday')} · {app.t('admin.userDue', { count: user.TotalDue })}</p>
      <button class="btn block" disabled={app.pending} onclick={() => app.post(`/ui/admin/remind?user_id=${user.UserID}`)}>{app.t('admin.sendUser')}</button>
    </section>
  {:else}
    <p class="muted center">{app.t('admin.noUsers')}</p>
  {/each}
{/if}
