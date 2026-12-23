<script lang="ts">
  import { app } from '../controller.svelte';
  import type { MessageKey } from '../i18n';
  import type { AccessAction, AdminAccount, AdminData, Cycle } from '../models';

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

  const requests = $derived(data.Requests ?? []);
  const accounts = $derived(data.Accounts ?? []);
  const events = $derived(data.Events ?? []);
  const date = (value: string) => new Date(value).toLocaleDateString(app.locale);
  const nameOf = (account: AdminAccount) => account.Labels?.join(', ') || app.t('admin.access.account', { id: account.ID });
  const eventName = (id: string, label: string) => {
    const account = accounts.find((a) => a.ID === id);
    return label || (account ? nameOf(account) : app.t('admin.access.account', { id }));
  };

  /** Shows the switch as the server last said until the server confirms the change. */
  function toggle(event: Event & { currentTarget: HTMLInputElement }, account: AdminAccount, right: 'ai' | 'audio'): void {
    const on = event.currentTarget.checked;
    event.currentTarget.checked = right === 'ai' ? account.AI : account.Audio;
    void app.changeAccess(`${right}_${on ? 'on' : 'off'}`, account.ID);
  }
</script>

{#snippet act(action: AccessAction, target: string, label: MessageKey, tone: '' | 'primary' | 'danger', confirm?: string)}
  <button class={['btn', tone]} disabled={app.pending} onclick={() => app.changeAccess(action, target, confirm)}>{app.t(label)}</button>
{/snippet}

<h2>{app.t('admin.title')}</h2>
{#if data.AccessError}<p class="notice bad" role="alert">{data.AccessError}</p>{/if}

{#if data.RequestsOpen || requests.length}
  <h3 class="section-title">{app.t('admin.access.requests')}</h3>
  <p class="hint">{app.t('admin.access.requestsHint')}</p>
  {#each requests as request (request.ID)}
    {@const name = request.Email || app.t('admin.access.noAddress')}
    <section class="card">
      <h4>{name}</h4>
      <p class="hint">{app.t('admin.access.requestedAt', { date: date(request.RequestedAt) })}</p>
      {#if request.Email && !request.EmailVerified}<p class="notice bad">{app.t('admin.access.unverified')}</p>{/if}
      <div class="grid-2">
        {@render act('approve', String(request.ID), 'admin.access.approve', 'primary')}
        {@render act('decline', String(request.ID), 'admin.access.decline', '', app.t('admin.access.confirmDecline', { name }))}
      </div>
    </section>
  {:else}
    <p class="muted center">{app.t('admin.access.noRequests')}</p>
  {/each}
{/if}

{#if accounts.length}
  <h3 class="section-title">{app.t('admin.access.accounts')}</h3>
  {#each accounts as account (account.ID)}
    {@const name = nameOf(account)}
    <section class="card">
      <h4>{name}</h4>
      <p class="chips">
        {#if account.Suspended}<span class="chip due">{app.t('admin.access.suspended')}</span>{/if}
        <span class="chip" class:accent={account.Admin}>{app.t(account.Admin ? 'admin.access.admin' : account.Listed ? 'admin.access.listed' : 'admin.access.approved')}</span>
      </p>
      <p class="hint">
        {#if account.Labels?.length}{app.t('admin.access.account', { id: account.ID })}<br />{/if}
        {account.LastUsedAt ? app.t('admin.access.devices', { count: account.Devices, date: date(account.LastUsedAt) }) : app.t('admin.access.noDevices')}
      </p>
      {#if !account.Admin && account.Suspended}
        <div class="actions">{@render act('restore', account.ID, 'admin.access.restore', '')}</div>
      {:else if !account.Admin}
        <label class="toggle">
          <span>{app.t('admin.access.ai')}</span>
          <input type="checkbox" checked={account.AI} disabled={app.pending} onchange={(event) => toggle(event, account, 'ai')} />
        </label>
        <label class="toggle">
          <span>{app.t('admin.access.audio')}<small class="muted">{app.t('admin.access.audioHint')}</small></span>
          <input type="checkbox" checked={account.Audio} disabled={app.pending} onchange={(event) => toggle(event, account, 'audio')} />
        </label>
        <div class="grid-2 actions">
          {@render act('sign_out', account.ID, 'admin.access.signOut', '', app.t('admin.access.confirmSignOut', { name }))}
          {@render act('suspend', account.ID, 'admin.access.suspend', 'danger', app.t('admin.access.confirmSuspend', { name }))}
        </div>
      {/if}
    </section>
  {/each}
{/if}

{#if events.length}
  <h3 class="section-title">{app.t('admin.access.history')}</h3>
  <ul class="grouped-list history">
    {#each events as event}
      <li>{app.t(`admin.access.event.${event.Action}`, { name: eventName(event.UserID, event.Label) })} <small class="muted">{new Date(event.At).toLocaleString(app.locale)}</small></li>
    {/each}
  </ul>
{/if}

<h3 class="section-title">{app.t('admin.reminders')}</h3>
{#if !data.RemindersConfigured}<p class="notice">{app.t('admin.notConfigured')}</p>{/if}
{#if data.StatusError || data.TriggerError}<p class="notice bad" role="alert">{data.StatusError || data.TriggerError}</p>{/if}

{#if data.Triggered}<section class="card"><h4>{app.t('admin.triggeredTitle')}</h4><p>{summary(data.Triggered)}</p></section>{/if}
{#if data.SendResult}
  <p class="notice" role="status">{app.t('admin.sendResult', { userId: data.SendResult.UserID, status: data.SendResult.Sent ? app.t('admin.sendSent') : (reasons[data.SendResult.Reason] ?? app.t('admin.reason.failed')) })}</p>
{/if}
{#if data.HasLast && data.Last}<section class="card"><h4>{app.t('admin.lastTitle')}</h4><p class="small">{data.Last.At}</p><p>{summary(data.Last)}</p></section>{/if}

{#if data.RemindersConfigured}
  <button class="btn primary block" disabled={app.pending} onclick={() => app.post('/ui/admin/remind')}>{app.t('admin.sendNow')}</button>
  {#each data.Users ?? [] as user}
    <section class="card">
      <h4>{app.t('admin.userHeading', { userId: user.UserID })}</h4>
      <p>{user.RemindedToday ? app.t('admin.remindedToday') : app.t('admin.waitingToday')} · {app.t('admin.userDue', { count: user.TotalDue })}</p>
      <button class="btn block" disabled={app.pending} onclick={() => app.post(`/ui/admin/remind?user_id=${user.UserID}`)}>{app.t('admin.sendUser')}</button>
    </section>
  {:else}
    <p class="muted center">{app.t('admin.noUsers')}</p>
  {/each}
{/if}

<style>
  h4 {
    margin: 0;
    font-size: var(--text-body);
    overflow-wrap: anywhere;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin: var(--space-2) 0;
  }
  .toggle {
    min-height: var(--target);
    padding-block: var(--space-2);
  }
  .actions {
    margin-top: var(--space-3);
  }
  .history {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .history li {
    padding: var(--space-3) var(--space-4);
    overflow-wrap: anywhere;
  }
  .history small {
    display: block;
  }
</style>
