import { dev } from '$app/env';
import { launchedByTelegram, loadTelegram } from '#lib/telegram.ts';

export const ssr = false;

export async function load(): Promise<void> {
  if (launchedByTelegram()) {
    // The app reads window.Telegram as soon as it mounts, so the script has to
    // be in place before the first render.
    await loadTelegram();
  } else if (!dev && 'serviceWorker' in navigator) {
    // Refused in some private windows; the app works the same without it.
    navigator.serviceWorker.register('/ui/service-worker.js', { type: 'module' }).catch(() => {});
  }
}
