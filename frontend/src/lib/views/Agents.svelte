<script lang="ts">
  import { app } from '../controller.svelte';
  import type { AgentsData } from '../models';

  let { data }: { data: AgentsData } = $props();

  const lifetimes = $derived<[string, string][]>([
    ['30', app.t('agents.lifetime.30')],
    ['90', app.t('agents.lifetime.90')],
    ['365', app.t('agents.lifetime.365')],
    ['0', app.t('agents.lifetime.never')],
  ]);
  const date = (value: string) => new Date(value).toLocaleDateString(app.locale);
  let copied = $state('');
  let tokenCard: HTMLElement | undefined = $state();

  $effect(() => {
    if (data.NewToken) tokenCard?.scrollIntoView({ block: 'center' });
  });

  async function copy(text: string): Promise<void> {
    try {
      await navigator.clipboard.writeText(text);
      copied = text;
    } catch {
      copied = '';
    }
  }
</script>

<h2>{app.t('agents.title')}</h2>
<p class="hint">{app.t('agents.intro')}</p>
{#if data.Suggest && !data.Guest}<p class="hint">{app.t('agents.suggestIntro')}</p>{/if}
{#if data.Error}<p class="notice bad" role="alert">{data.Error}</p>{/if}

{#if data.Guest}
  <p class="notice">{app.t('agents.guest')}</p>
{:else}
  {#if data.NewToken}
    <section class="card" aria-live="polite" bind:this={tokenCard}>
      <h3>{app.t('agents.new.title')}</h3>
      <p class="hint">{app.t('agents.new.once')}</p>
      <input class="secret" readonly value={data.NewToken} aria-label={app.t('agents.new.title')} onfocus={(event) => event.currentTarget.select()} />
      <button class="btn block" onclick={() => copy(data.NewToken)}>{copied === data.NewToken ? app.t('agents.new.copied') : app.t('agents.new.copy')}</button>
    </section>
  {/if}

  {#if data.ServerURL}
    <section class="card">
      <h3>{app.t('agents.apps.title')}</h3>
      <p class="hint">{app.t('agents.apps.hint')}</p>
      <input class="secret" readonly value={data.ServerURL} aria-label={app.t('agents.apps.url')} onfocus={(event) => event.currentTarget.select()} />
      <button class="btn block" onclick={() => copy(data.ServerURL)}>{copied === data.ServerURL ? app.t('agents.new.copied') : app.t('agents.apps.copy')}</button>
      {#if data.Apps?.length}
        <ul class="tokens">
          {#each data.Apps as connected (connected.ClientID)}
            <li>
              <span>
                <strong>{connected.Name}</strong>
                <small class="muted">
                  {connected.Host}
                  · {app.t('agents.apps.connected', { date: date(connected.ConnectedAt) })}
                  · {app.t('agents.tokens.lastUsed', { date: date(connected.LastUsedAt) })}
                  {#if connected.CanSuggest}· {app.t('agents.canSuggest')}{/if}
                </small>
              </span>
              <form onsubmit={(event) => app.submitForm(event, '/ui/agents')}>
                <input type="hidden" name="action" value="disconnect" />
                <input type="hidden" name="client_id" value={connected.ClientID} />
                <button class="btn danger" disabled={app.pending}>{app.t('agents.apps.disconnect')}</button>
              </form>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="muted">{app.t('agents.apps.none')}</p>
      {/if}
    </section>
  {/if}

  <section class="card">
    <h3>{app.t('agents.tokens.title')}</h3>
    <p class="hint">{app.t('agents.tokens.hint')}</p>
    {#if data.Tokens?.length}
      <ul class="tokens">
        {#each data.Tokens as token (token.ID)}
          <li>
            <span>
              <strong>{token.Name}</strong>
              <small class="muted">
                {app.t('agents.tokens.created', { date: date(token.CreatedAt) })}
                · {token.ExpiresAt ? app.t('agents.tokens.expires', { date: date(token.ExpiresAt) }) : app.t('agents.tokens.noExpiry')}
                · {token.LastUsedAt ? app.t('agents.tokens.lastUsed', { date: date(token.LastUsedAt) }) : app.t('agents.tokens.unused')}
                {#if token.CanSuggest}· {app.t('agents.canSuggest')}{/if}
              </small>
            </span>
            <form onsubmit={(event) => app.submitForm(event, '/ui/agents')}>
              <input type="hidden" name="action" value="revoke" />
              <input type="hidden" name="id" value={token.ID} />
              <button class="btn danger" disabled={app.pending}>{app.t('agents.tokens.revoke')}</button>
            </form>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="muted">{app.t('agents.tokens.none')}</p>
    {/if}
  </section>

  <form class="card" onsubmit={(event) => app.submitForm(event, '/ui/agents')}>
    <h3>{app.t('agents.create.title')}</h3>
    <input type="hidden" name="action" value="create" />
    <label class="field">{app.t('agents.create.name')}<input name="name" maxlength="64" required placeholder={app.t('agents.create.namePlaceholder')} /></label>
    <label class="field">{app.t('agents.create.lifetime')}
      <select name="days">
        {#each lifetimes as [value, label]}<option {value} selected={value === '90'}>{label}</option>{/each}
      </select>
    </label>
    {#if data.Suggest}
      <label class="suggest"><input type="checkbox" name="suggest" value="1" /> <span>{app.t('agents.create.suggest')}</span></label>
    {/if}
    <button class="btn primary block" disabled={app.pending}>{app.t('agents.create.submit')}</button>
  </form>
{/if}

<style>
  .suggest {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
    margin-block: var(--space-3);
  }
  .secret {
    width: 100%;
    font-family: ui-monospace, monospace;
    margin-block: var(--space-2);
  }
  .tokens {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .tokens li {
    display: flex;
    gap: var(--space-3);
    align-items: center;
    justify-content: space-between;
    padding-block: var(--space-2);
    border-top: 1px solid var(--line);
  }
  .tokens li:first-child {
    border-top: none;
  }
  .tokens span {
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
</style>
