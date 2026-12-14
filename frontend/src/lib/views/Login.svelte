<script lang="ts">
  import { app } from '../controller.svelte';

  let code = $state('');

  function submit(event: SubmitEvent): void {
    event.preventDefault();
    if (code.trim()) void app.signInWithCode(code.trim());
  }
</script>

<section class="login">
  <h1 class="brand">nihon<span>-go</span></h1>
  <p class="muted center">登入後會使用你在 Telegram 的學習紀錄。</p>
  <form class="card" onsubmit={submit}>
    <p>請傳送 <code>/otp</code> 給 Telegram 機器人，並輸入登入碼。</p>
    {#if app.config?.DevMode}<p class="hint">開發模式的登入碼請查看伺服器終端機輸出。</p>{/if}
    <label class="field">登入碼
      <input bind:value={code} autocomplete="one-time-code" autocapitalize="off" spellcheck="false" required />
    </label>
    <button class="btn primary block" disabled={app.pending}>登入</button>
  </form>
  {#if app.config?.AllowGuest}
    <button class="btn block" disabled={app.pending} onclick={() => app.signInAsGuest()}>以訪客開始</button>
    <p class="hint center">訪客的學習紀錄不會轉移到你的帳號。</p>
  {/if}
  {#if app.canResume}<button class="btn ghost block" onclick={() => app.resumeAccount()}>返回</button>{/if}
</section>
