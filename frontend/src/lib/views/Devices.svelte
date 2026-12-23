<script lang="ts">
  import { app } from '../controller.svelte';
  import type { DevicesData } from '../models';

  let { data }: { data: DevicesData } = $props();

  const date = (value: string) => new Date(value).toLocaleDateString(app.locale);
  const devices = $derived(data.Devices ?? []);
  const identities = $derived(data.Identities ?? []);
  const address = `${location.host}/ui/`;
</script>

<h2>{app.t('devices.title')}</h2>
<p class="hint">{app.t(data.Guest ? 'devices.guest' : 'devices.intro')}</p>
{#if data.Notice}<p class="notice" role="status">{data.Notice}</p>{/if}
{#if data.Error}<p class="notice bad" role="alert">{data.Error}</p>{/if}

<section class="card">
  <ul class="devices">
    {#each devices as device (device.ID)}
      <li>
        <span>
          <strong>{device.Name || app.t('devices.unknown')}</strong>
          {#if device.Current}<small>{app.t('devices.current')}</small>{/if}
          <small class="muted">{app.t('devices.lastUsed', { date: date(device.LastUsedAt) })} · {app.t('devices.signedIn', { date: date(device.CreatedAt) })}</small>
        </span>
        {#if !device.Current}
          <form onsubmit={(event) => app.submitForm(event, '/ui/devices')}>
            <input type="hidden" name="action" value="revoke" />
            <input type="hidden" name="id" value={device.ID} />
            <button class="btn danger" disabled={app.pending}>{app.t('devices.revoke')}</button>
          </form>
        {/if}
      </li>
    {/each}
  </ul>
  {#if devices.filter((device) => !device.Current).length > 1}
    <button class="btn danger block" disabled={app.pending} onclick={() => app.signOutOthers()}>{app.t('devices.revokeOthers')}</button>
  {/if}
</section>

{#if data.CanAdd}
  <section class="card" aria-live="polite">
    <h3>{app.t('devices.add.title')}</h3>
    {#if data.NewCode}
      <p>{app.t('devices.add.steps', { address })}</p>
      <output class="new-code">{data.NewCode}</output>
      <p class="hint">{app.t('devices.add.once')}</p>
    {:else}
      <p class="hint">{app.t('devices.add.hint')}</p>
    {/if}
    <form onsubmit={(event) => app.submitForm(event, '/ui/devices')}>
      <input type="hidden" name="action" value="add" />
      <button class="btn block" disabled={app.pending}>{app.t(data.NewCode ? 'devices.add.again' : 'devices.add.button')}</button>
    </form>
  </section>
{/if}

{#if identities.length || (data.Provider && !app.inTelegram)}
  <section class="card">
    <h3>{app.t('devices.external.title')}</h3>
    <p class="hint">{app.t('devices.external.hint')}</p>
    {#if identities.length}
      <ul class="devices">
        {#each identities as identity (identity.ID)}
          <li>
            <span>{identity.Label}</span>
            <form onsubmit={(event) => app.submitForm(event, '/ui/devices')}>
              <input type="hidden" name="action" value="unlink" />
              <input type="hidden" name="id" value={identity.ID} />
              <button class="btn danger" disabled={app.pending}>{app.t('devices.external.unlink')}</button>
            </form>
          </li>
        {/each}
      </ul>
    {/if}
    {#if data.Provider && !app.inTelegram}
      <button class="btn block" disabled={app.pending} onclick={() => app.openProvider('link')}>{app.t('devices.external.link', { provider: data.Provider })}</button>
    {/if}
  </section>
{/if}

{#if !app.inTelegram}
  <button class="btn block" disabled={app.pending} onclick={() => app.signOut(data.Guest)}>{app.t('devices.signOut')}</button>
{/if}

<style>
  .new-code {
    display: block;
    margin-block: var(--space-3);
    font-family: ui-monospace, monospace;
    font-size: var(--text-jumbo);
    text-align: center;
    user-select: all;
  }
  .devices {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .devices li {
    display: flex;
    gap: var(--space-3);
    align-items: center;
    justify-content: space-between;
    padding-block: var(--space-2);
    border-top: 1px solid var(--line);
  }
  .devices li:first-child {
    border-top: none;
  }
  .devices span {
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
</style>
