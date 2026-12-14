<script lang="ts">
  import { app } from '../controller.svelte';
  import type { Question } from '../models';

  // The handwriting drill: the learner writes the kana in a box, then lays the
  // standard glyph over the drawing and grades it themselves. Nothing reads the
  // strokes; the self-check is the honest grader for free handwriting.
  let { q, done = false }: { q: Question; done?: boolean } = $props();

  type Point = [number, number];
  // Raw: a stroke grows point by point while drawn, and redraw() reads it directly.
  let strokes = $state.raw<Point[][]>([]);
  let revealed = $state(false);
  let canvas = $state<HTMLCanvasElement>();
  let drawing: Point[] | null = null;
  const locked = $derived(app.pending || app.answerToRetry !== null);
  const showGlyph = $derived(revealed || done);

  // Points are stored as fractions of the box, so a resize or a rotated phone redraws them in place.
  function point(event: PointerEvent): Point {
    const box = canvas!.getBoundingClientRect();
    return [(event.clientX - box.left) / box.width, (event.clientY - box.top) / box.height];
  }

  function redraw(): void {
    const c = canvas;
    if (!c) return;
    const box = c.getBoundingClientRect();
    const ratio = window.devicePixelRatio || 1;
    const width = Math.round(box.width * ratio);
    if (c.width !== width || c.height !== width) {
      c.width = width;
      c.height = width;
    }
    const ctx = c.getContext('2d');
    if (!ctx) return;
    ctx.clearRect(0, 0, c.width, c.height);
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    ctx.lineWidth = c.width * 0.045;
    ctx.strokeStyle = getComputedStyle(c).color;
    for (const stroke of strokes) {
      ctx.beginPath();
      stroke.forEach(([x, y], index) => {
        if (index === 0) ctx.moveTo(x * c.width, y * c.height);
        else ctx.lineTo(x * c.width, y * c.height);
      });
      // A tap with no movement still leaves a dot.
      if (stroke.length === 1) ctx.lineTo(stroke[0][0] * c.width + 0.1, stroke[0][1] * c.height);
      ctx.stroke();
    }
  }

  $effect(() => {
    void strokes.length;
    redraw();
  });

  $effect(() => {
    const c = canvas;
    if (!c) return;
    const observer = new ResizeObserver(() => redraw());
    observer.observe(c);
    return () => observer.disconnect();
  });

  function start(event: PointerEvent): void {
    if (revealed || done || locked) return;
    event.preventDefault();
    canvas!.setPointerCapture(event.pointerId);
    drawing = [point(event)];
    strokes = [...strokes, drawing];
  }

  function move(event: PointerEvent): void {
    if (!drawing) return;
    event.preventDefault();
    drawing.push(point(event));
    redraw();
  }

  function end(): void {
    drawing = null;
  }

  function undo(): void {
    strokes = strokes.slice(0, -1);
  }

  function clear(): void {
    strokes = [];
  }
</script>

<section class="write">
  <div class="write-box" class:checked={showGlyph}>
    <canvas
      bind:this={canvas}
      aria-label={app.t(q.Kanji ? 'write.canvasAriaKanji' : 'write.canvasAria', { prompt: q.Prompt })}
      onpointerdown={start}
      onpointermove={move}
      onpointerup={end}
      onpointercancel={end}
    ></canvas>
    {#if showGlyph}<span class="write-glyph" lang="ja" aria-hidden="true">{q.Answer}</span>{/if}
  </div>

  {#if done}
    <!-- The verdict and the glyph card below say the rest. -->
  {:else if revealed}
    <p class="hint">{app.t('write.revealHint')}</p>
    <button class="btn primary block" disabled={locked} onclick={() => app.answer(q.Answer)}>{app.t('write.correct')}</button>
    <button class="btn block" disabled={locked} onclick={() => app.answer('')}>{app.t('write.wrong')}</button>
  {:else}
    <p class="hint">{app.t(q.Kanji ? 'write.drawHintKanji' : 'write.drawHint')}</p>
    <button class="btn primary block" disabled={locked || strokes.length === 0} onclick={() => (revealed = true)}>{app.t('write.check')}</button>
    <div class="write-tools">
      <button class="btn ghost" disabled={locked || strokes.length === 0} onclick={undo}>{app.t('write.undo')}</button>
      <button class="btn ghost" disabled={locked || strokes.length === 0} onclick={clear}>{app.t('write.clear')}</button>
    </div>
    <button class="btn ghost block skip" disabled={locked} onclick={() => app.answer('')}>{app.t('quiz.dontKnow')}</button>
  {/if}
</section>
