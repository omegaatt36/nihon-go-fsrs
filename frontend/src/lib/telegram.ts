// Telegram Mini App integration. Outside Telegram (plain browser, dev mode)
// `window.Telegram.WebApp` is absent and every helper here is a no-op.

const COLORS = { light: '#faf8f4', dark: '#14151a' };

export interface TelegramContext {
  tg: TelegramWebApp | null;
  initData: string;
}

/**
 * Initializes the SDK and hands its initData to the caller for server-side HMAC
 * verification. Inside the WebView, Telegram's colour scheme decides the dark
 * theme: the OS setting is ignored on purpose, or a user with dark Telegram on
 * a light OS would get a light page over Telegram's dark chrome.
 */
export function initTelegram(devMode: boolean, onBack: () => void): TelegramContext {
  const tg = window.Telegram?.WebApp;
  if (devMode || !tg) return { tg: null, initData: '' };
  tg.ready();
  tg.expand();
  // Swiping down inside a drill would otherwise minimize the whole Mini App.
  tg.disableVerticalSwipes?.();

  const applyScheme = () => {
    const dark = tg.colorScheme === 'dark';
    document.documentElement.classList.toggle('dark', dark);
    tg.setHeaderColor?.(COLORS[dark ? 'dark' : 'light']);
    tg.setBackgroundColor?.(COLORS[dark ? 'dark' : 'light']);
  };
  applyScheme();
  tg.onEvent?.('themeChanged', applyScheme);
  tg.BackButton.onClick?.(onBack);
  return { tg, initData: tg.initData || '' };
}

/** Haptics are cosmetic: some clients throw when the same notification fires too quickly. */
export function haptic(tg: TelegramWebApp | null, correct: boolean): void {
  try {
    tg?.HapticFeedback?.notificationOccurred?.(correct ? 'success' : 'error');
  } catch {
    // ignored
  }
}

export function setBackButton(tg: TelegramWebApp | null, visible: boolean): void {
  try {
    if (visible) tg?.BackButton.show();
    else tg?.BackButton.hide();
  } catch {
    // Older clients lack BackButton.
  }
}

/** Telegram's native dialog inside the WebView; `window.confirm` is unreliable there. */
export function confirmDialog(tg: TelegramWebApp | null, message: string): Promise<boolean> {
  if (tg?.showConfirm) return new Promise((resolve) => tg.showConfirm!(message, resolve));
  return Promise.resolve(window.confirm(message));
}

/** Follows the OS colour scheme when not inside Telegram. */
export function followSystemScheme(): void {
  const media = matchMedia('(prefers-color-scheme: dark)');
  const apply = () => document.documentElement.classList.toggle('dark', media.matches);
  apply();
  media.addEventListener('change', apply);
}
