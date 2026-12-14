<script lang="ts">
  import { app } from '../controller.svelte';
  import Choice from '../components/Choice.svelte';
  import { KINDS } from '../settings';

  const lengths: [string, string][] = [['10', '10 題'], ['20', '20 題'], ['0', '不限']];
  let length = $state(String(app.prefs.sessionLength));
</script>

<h2>設定</h2>

<label class="card toggle">
  <span>
    自動播放語音
    <small class="muted">答題後自動播放正確發音</small>
  </span>
  <input type="checkbox" checked={app.prefs.autoAudio} onchange={(event) => app.setPrefs({ autoAudio: event.currentTarget.checked })} />
</label>
<label class="card toggle">
  <span>
    答對後自動下一題
    <small class="muted">點一下畫面即可暫停，慢慢讀例句</small>
  </span>
  <input type="checkbox" checked={app.prefs.autoNext} onchange={(event) => app.setPrefs({ autoNext: event.currentTarget.checked })} />
</label>

<Choice legend="每回合題數" options={lengths} bind:value={length} onchange={() => app.setPrefs({ sessionLength: Number(length) })} />

<section class="card reset">
  <h3>清除學習紀錄</h3>
  <p class="muted small">還沒準備好的練習可以整個重來：該練習的進度、複習排程與答題紀錄都會清除，其他練習不受影響。</p>
  {#each KINDS as kind}
    <button class="btn danger block" disabled={app.pending} onclick={() => app.resetProgress(kind)}>清除{app.config?.Labels.ui?.[kind] ?? kind}紀錄</button>
  {/each}
</section>

<section class="card account">
  <p class="muted small">使用其他帳號練習？</p>
  <button class="btn block" onclick={() => app.switchAccount()}>切換帳號</button>
</section>
