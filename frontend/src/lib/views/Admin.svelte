<script lang="ts">
  import { app } from '../controller.svelte';
  import type { AdminData, Cycle } from '../models';

  let { data }: { data: AdminData } = $props();

  const summary = (c: Cycle) =>
    `掃描 ${c.Scanned} 人 / 已傳送 ${c.Sent} / 失敗 ${c.Failed} / 今日已傳送略過 ${c.SkippedDedup} / 無待複習略過 ${c.SkippedSilent} / 未啟用略過 ${c.SkippedOptedOut} / 未到時間略過 ${c.SkippedWaiting} / 讀取失敗略過 ${c.SkippedErrored}`;
  const reasons: Record<string, string> = {
    already_sent: '今日已傳送過，因此略過',
    nothing_due: '今日沒有待複習項目，因此未傳送',
    disabled: '未啟用提醒，因此未傳送',
  };
</script>

<h2>管理後台</h2>
{#if !data.RemindersConfigured}<p class="notice">提醒功能未啟用，無法顯示狀態或手動執行。</p>{/if}
{#if data.StatusError || data.TriggerError}<p class="notice bad" role="alert">{data.StatusError || data.TriggerError}</p>{/if}

{#if data.Triggered}<section class="card"><h3>已執行提醒</h3><p>{summary(data.Triggered)}</p></section>{/if}
{#if data.SendResult}
  <p class="notice" role="status">使用者 {data.SendResult.UserID}：{data.SendResult.Sent ? '已傳送' : (reasons[data.SendResult.Reason] ?? '傳送失敗')}</p>
{/if}
{#if data.HasLast && data.Last}<section class="card"><h3>上次提醒結果</h3><p class="small">{data.Last.At}</p><p>{summary(data.Last)}</p></section>{/if}

{#if data.RemindersConfigured}
  <button class="btn primary block" disabled={app.pending} onclick={() => app.post('/ui/admin/remind')}>立即傳送提醒</button>
  {#each data.Users ?? [] as user}
    <section class="card">
      <h3>使用者 {user.UserID}</h3>
      <p>{user.RemindedToday ? '今日已傳送（會略過）' : '今日尚未傳送'} · 待複習共 {user.TotalDue} 題</p>
      <button class="btn block" disabled={app.pending} onclick={() => app.post(`/ui/admin/remind?user_id=${user.UserID}`)}>傳送給此使用者</button>
    </section>
  {:else}
    <p class="muted center">沒有使用者。</p>
  {/each}
{/if}
