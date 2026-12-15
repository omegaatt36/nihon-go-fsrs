interface TelegramBackButton {
  show(): void;
  hide(): void;
  onClick?(handler: () => void): void;
  offClick?(handler: () => void): void;
}

interface TelegramHapticFeedback {
  notificationOccurred?(type: 'success' | 'error' | 'warning'): void;
  selectionChanged?(): void;
}

interface TelegramWebAppUser {
  id?: number;
  first_name?: string;
  username?: string;
  language_code?: string;
}

interface TelegramWebApp {
  colorScheme: 'light' | 'dark';
  initData: string;
  initDataUnsafe?: { user?: TelegramWebAppUser };
  ready(): void;
  expand(): void;
  setHeaderColor?(color: string): void;
  setBackgroundColor?(color: string): void;
  disableVerticalSwipes?(): void;
  showConfirm?(message: string, callback: (confirmed: boolean) => void): void;
  onEvent?(event: string, handler: () => void): void;
  offEvent?(event: string, handler: () => void): void;
  isVersionAtLeast?(version: string): boolean;
  BackButton?: TelegramBackButton;
  HapticFeedback?: TelegramHapticFeedback;
}

interface Window {
  Telegram?: { WebApp: TelegramWebApp };
}
