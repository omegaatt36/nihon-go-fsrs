/** Whether this browser can show notifications. On an iPhone only the installed app can. */
export function pushSupported(): boolean {
  return 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
}

/**
 * Asks for permission and subscribes this browser to the server that key names.
 * Returns what the server needs to send to it, or undefined when the learner
 * said no. Call it straight from a tap: Safari asks only then.
 */
export async function subscribePush(key: string): Promise<Record<string, string> | undefined> {
  if ((await Notification.requestPermission()) !== 'granted') return undefined;
  // `ready` alone would wait forever where the worker could not be installed.
  if (!(await navigator.serviceWorker.getRegistration())) throw new Error('no service worker');
  const { pushManager } = await navigator.serviceWorker.ready;
  // A subscription made for another server key would be refused, not replaced.
  await (await pushManager.getSubscription())?.unsubscribe();
  const { endpoint, keys } = (await pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })).toJSON();
  if (!endpoint || !keys?.p256dh || !keys.auth) throw new Error('incomplete push subscription');
  return { endpoint, p256dh: keys.p256dh, auth: keys.auth };
}

/** Drops this browser's own subscription, if any. The server forgets its copy separately. */
export async function unsubscribePush(): Promise<void> {
  const registration = await navigator.serviceWorker.getRegistration();
  await (await registration?.pushManager.getSubscription())?.unsubscribe();
}
