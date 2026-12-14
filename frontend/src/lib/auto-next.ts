/** Advancement uses a timer so reduced-motion CSS cannot change drill behavior. */
export function autoNext(ms: number, advance: () => void, events: EventTarget = window): () => void {
  const timer = setTimeout(() => { cleanup(); advance(); }, ms);
  function cleanup(): void {
    clearTimeout(timer);
    events.removeEventListener('pointerdown', cleanup);
    events.removeEventListener('keydown', cleanup);
    events.removeEventListener('wheel', cleanup);
    events.removeEventListener('scroll', cleanup);
  }
  events.addEventListener('pointerdown', cleanup);
  events.addEventListener('keydown', cleanup);
  events.addEventListener('wheel', cleanup, { passive: true });
  events.addEventListener('scroll', cleanup, { passive: true });
  return cleanup;
}
