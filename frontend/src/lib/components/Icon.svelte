<script module lang="ts">
  const paths = {
    back: 'M20 12H4m7-7-7 7 7 7',
    close: 'M5 5l14 14M5 19 19 5',
    prev: 'm15 5-7 7 7 7',
    next: 'm9 5 7 7-7 7',
    external: 'M14 4h6v6m0-6-9 9m7 2v5H4V6h5',
    check: 'm5 12 5 5 9-10',
    target: 'M21 12a9 9 0 1 1-9-9m5 9a5 5 0 1 1-5-5m0 5 8-8m-3-1v4h4',
    stats: 'M4 20V10m8 10V4m8 16v-7',
    book: 'M12 6Q7 3 2 5v14q5-2 10 1 5-3 10-1V5Q17 3 12 6v14',
    settings: 'M3 7h4m6 0h8M3 17h8m6 0h4M13 7a3 3 0 1 1-6 0 3 3 0 1 1 6 0Zm4 10a3 3 0 1 1-6 0 3 3 0 1 1 6 0Z',
    reading: 'M5 3h14v18H5zM9 8h6m-6 4h6m-6 4h3',
    mic: 'M9 5a3 3 0 0 1 6 0v6a3 3 0 0 1-6 0ZM5 10v1a7 7 0 0 0 14 0v-1m-7 8v4',
    speaker: 'M11 5 6 9H3v6h3l5 4ZM15.5 8.5a5 5 0 0 1 0 7m3-10a9 9 0 0 1 0 13',
    play: 'M7 4v16l13-8Z',
    stop: 'M6 6h12v12H6Z',
    help: 'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0ZM9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .8-1 1.5v.7m0 3.5h.01',
    idea: 'M9 18h6m-5 3h4M12 3a6 6 0 0 0-3.6 10.8c.4.3.6.8.6 1.3V16h6v-.9c0-.5.2-1 .6-1.3A6 6 0 0 0 12 3Z',
    chat: 'M3 5h18v13H10l-5 4v-4H3zM8 10h8m-8 4h5',
    streak: 'M12 2c1 6-5 6-5 11l-2-2a8 8 0 1 0 14 0l-2 3c1-6-2-9-5-12Z',
  };
</script>

<script lang="ts">
  let { name }: { name: keyof typeof paths } = $props();
</script>

<svg aria-hidden="true" focusable="false" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
  <path d={paths[name]} />
</svg>

<style>
  svg { display: block; flex: none; width: var(--icon-size, 1.25rem); height: var(--icon-size, 1.25rem); }
</style>
