// Loading the Telegram SDK in a regular browser also creates WebApp.
// Only use native navigation when there is a Mini App launch context.

export interface TelegramContext {
  tg: TelegramWebApp | null;
  initData: string;
  dispose?: () => void;
}

/**
 * Initializes the SDK and hands its initData to the caller for server-side HMAC
 * verification. Inside the WebView, Telegram's colour scheme decides the dark
 * theme: the OS setting is ignored on purpose, or a user with dark Telegram on
 * a light OS would get a light page over Telegram's dark chrome.
 */
export function initTelegram(devMode: boolean, onBack: () => void): TelegramContext {
  const tg = window.Telegram?.WebApp;
  if (devMode || !tg || (!tg.initData && !tg.initDataUnsafe?.user)) return { tg: null, initData: '' };
  tg.ready();
  tg.expand();
  // Swiping down inside a drill would otherwise minimize the whole Mini App.
  if (tg.isVersionAtLeast?.('7.7')) tg.disableVerticalSwipes?.();

  const applyScheme = () => {
    const dark = tg.colorScheme === 'dark';
    document.documentElement.classList.toggle('dark', dark);
    // Read after the toggle so Telegram's chrome matches the page's own --bg.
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

/** Haptics are cosmetic: some clients throw when the same notification fires too quickly. */
export function haptic(tg: TelegramWebApp | null, correct: boolean): void {
  try {
    tg?.HapticFeedback?.notificationOccurred?.(correct ? 'success' : 'error');
  } catch {
    // ignored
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

/** Telegram can minimize a WebView without navigating away from the page. */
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

/** Telegram's native dialog inside the WebView; `window.confirm` is unreliable there. */
export function confirmDialog(tg: TelegramWebApp | null, message: string): Promise<boolean> {
  if (tg?.showConfirm) return new Promise((resolve) => tg.showConfirm!(message, resolve));
  return Promise.resolve(window.confirm(message));
}

/** Follows the OS colour scheme when not inside Telegram. */
export function followSystemScheme(): () => void {
  const media = matchMedia('(prefers-color-scheme: dark)');
  const apply = () => document.documentElement.classList.toggle('dark', media.matches);
  apply();
  media.addEventListener('change', apply);
  return () => media.removeEventListener('change', apply);
}
