import { loadTelegram } from '#lib/telegram.ts';

export const ssr = false;

// The app reads window.Telegram as soon as it mounts, so the script has to be
// in place before the first render.
export const load = () => loadTelegram();
