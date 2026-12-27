const SDK_URL = 'https://telegram.org/js/telegram-web-app.js';
const LAUNCHED_KEY = 'nihongo_telegram';

export function launchedByTelegram(): boolean {
  if ('TelegramWebviewProxy' in window) return true;
  const launched = location.hash.includes('tgWebApp');
  try {
    if (launched) sessionStorage.setItem(LAUNCHED_KEY, '1');
    return launched || sessionStorage.getItem(LAUNCHED_KEY) === '1';
  } catch {
    return launched;
  }
}

export async function loadTelegram(): Promise<void> {
  if (window.Telegram || !launchedByTelegram()) return;
  await new Promise<void>((resolve) => {
    const script = document.createElement('script');
    script.src = SDK_URL;
    script.onload = script.onerror = () => resolve();
    document.head.append(script);
  });
}

export interface TelegramContext {
  tg: TelegramWebApp | null;
  initData: string;
  dispose?: () => void;
}

export function initTelegram(devMode: boolean, onBack: () => void): TelegramContext {
  const tg = window.Telegram?.WebApp;
  if (devMode || !tg || (!tg.initData && !tg.initDataUnsafe?.user)) return { tg: null, initData: '' };
  tg.ready();
  tg.expand();
  // why: a swipe down inside a drill would otherwise minimize the whole Telegram Mini App
  if (tg.isVersionAtLeast?.('7.7')) tg.disableVerticalSwipes?.();

  const applyScheme = () => {
    const dark = tg.colorScheme === 'dark';
    document.documentElement.classList.toggle('dark', dark);
    const color = getComputedStyle(document.documentElement).getPropertyValue('--bg').trim();
    if (!color) return;
    if (tg.isVersionAtLeast?.('6.9')) tg.setHeaderColor?.(color);
    if (tg.isVersionAtLeast?.('6.1')) tg.setBackgroundColor?.(color);
  };
  applyScheme();
  tg.onEvent?.('themeChanged', applyScheme);
  if (tg.isVersionAtLeast?.('6.1')) tg.BackButton?.onClick?.(onBack);
  return {
    tg, initData: tg.initData || '',
    dispose() {
      tg.offEvent?.('themeChanged', applyScheme);
      tg.BackButton?.offClick?.(onBack);
    },
  };
}

export function haptic(tg: TelegramWebApp | null, correct: boolean): void {
  try {
    tg?.HapticFeedback?.notificationOccurred?.(correct ? 'success' : 'error');
  } catch {
  }
}

export function setBackButton(tg: TelegramWebApp | null, visible: boolean): boolean {
  if (!tg?.isVersionAtLeast?.('6.1') || !tg.BackButton?.onClick) return false;
  try {
    if (visible) tg.BackButton.show();
    else tg.BackButton.hide();
    return visible;
  } catch {
    return false;
  }
}

export function onBackground(stop: () => void): () => void {
  const tg = window.Telegram?.WebApp;
  const visibility = () => { if (document.hidden) stop(); };
  document.addEventListener('visibilitychange', visibility);
  window.addEventListener('pagehide', stop);
  tg?.onEvent?.('deactivated', stop);
  return () => {
    document.removeEventListener('visibilitychange', visibility);
    window.removeEventListener('pagehide', stop);
    tg?.offEvent?.('deactivated', stop);
  };
}

export function confirmDialog(tg: TelegramWebApp | null, message: string): Promise<boolean> {
  if (tg?.showConfirm) return new Promise((resolve) => tg.showConfirm!(message, resolve));
  return Promise.resolve(window.confirm(message));
}

export function followSystemScheme(): () => void {
  const media = matchMedia('(prefers-color-scheme: dark)');
  const apply = () => document.documentElement.classList.toggle('dark', media.matches);
  apply();
  media.addEventListener('change', apply);
  return () => media.removeEventListener('change', apply);
}
