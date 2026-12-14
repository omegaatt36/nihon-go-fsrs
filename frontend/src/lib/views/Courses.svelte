<script lang="ts">
  import { app } from '../controller.svelte';
  import type { CoursesData } from '../models';

  let { data }: { data: CoursesData } = $props();

  let text = $state('');
  $effect.pre(() => { text = data.Data ?? ''; });

  const EXAMPLE = `{
  "book": "我的課本 第一冊",
  "lesson": 1,
  "title": "第 1 課",
  "words": [
    { "ja": "私", "kana": "わたし", "zh": "我", "pos": "代名詞" },
    { "ja": "学生", "kana": "がくせい", "zh": "學生", "pos": "名詞" }
  ],
  "examples": [
    { "ja": "私は学生です。", "zh": "我是學生。" }
  ]
}`;

  async function pick(event: Event): Promise<void> {
    const file = (event.currentTarget as HTMLInputElement).files?.[0];
    if (file) text = await file.text();
  }
</script>

<h2>我的課本</h2>

{#if data.Error}<p class="notice bad" role="alert">{data.Error}</p>{/if}

<div class="list">
  {#each data.Courses ?? [] as course}
    <button class="word-row" onclick={() => app.go(`/ui/course?id=${course.ID}`)}>
      <span class="word-main"><strong>{course.Title}</strong></span>
      <span class="word-meta">
        <small class="muted">{course.Lessons} 課 · {course.Entries} 字（{course.Matched} 字可練習）· 上到第 {course.CurrentLesson} 課</small>
      </span>
    </button>
  {:else}
    <p class="muted">還沒有課本。把課本的單字表整理成下面的格式匯入，就能照課次複習。</p>
  {/each}
</div>

{#if data.Guest}
  <p class="notice">訪客模式不能匯入課本，請先登入。</p>
{:else}
  <form class="card" onsubmit={(event) => app.submitForm(event, '/ui/courses/import')}>
    <h3>匯入課本</h3>
    <label class="field">選擇 JSON 檔<input type="file" accept=".json,application/json" onchange={pick} /></label>
    <label class="field">或直接貼上內容<textarea name="data" rows="8" spellcheck="false" bind:value={text} required></textarea></label>
    <button class="btn primary block" disabled={app.pending || !text.trim()}>匯入</button>
    <p class="hint">一課一個檔案時，只會換掉同一本書裡同課號的內容；整本檔案會把同名課本整本換掉。上到第幾課都會保留。內容只存在這個帳號的資料裡。</p>
  </form>
{/if}

<details class="card">
  <summary>檔案格式</summary>
  <p class="hint">一個檔案放一課：book 是書名，lesson 是課號，words 列出單字的寫法（ja）、假名（kana）、中文（zh）和詞性（pos），examples 放例句。寫法和假名會用來對照內建的 JLPT 單字表，對到的字才會出題，並和單字練習共用進度與音檔。</p>
  <pre class="code">{EXAMPLE}</pre>
  <p class="hint">整本一次匯入也可以：寫成 {'{'} "book": "…", "lessons": [ 每課 ] {'}'}，或把幾課放進一個陣列。</p>
</details>
