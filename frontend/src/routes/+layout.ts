import { dev } from '$app/env';
import { launchedByTelegram, loadTelegram } from '#lib/telegram.ts';

export const ssr = false;

export async function load(): Promise<void> {
  if (launchedByTelegram()) {
    await loadTelegram();
  } else if (!dev && 'serviceWorker' in navigator) {
    navigator.serviceWorker.register('/ui/service-worker.js', { type: 'module' }).catch(() => {});
  }
}
