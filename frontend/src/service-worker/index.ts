// Keeps the app's own files so an installed app opens at once, and opens its
// own "check your connection" screen when the server cannot be reached. Study
// data, sign-in and audio always go to the server and are never stored here.
// It also shows the reminders the server sends as notifications.
import { version } from '$app/env';
import { immutable } from '$app/manifest';
import { self } from '$app/service-worker';

const CACHE = `shell-${version}`;
const SHELL = '/ui/';
const FILES = new Set(immutable.map(({ path }) => SHELL + path));

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(CACHE).then((cache) => cache.addAll([SHELL, ...FILES])));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(caches.keys().then((keys) => Promise.all(keys.filter((key) => key !== CACHE).map((key) => caches.delete(key)))));
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;
  // The server decides which release a page gets; the stored page is only for
  // when it does not answer.
  if (request.mode === 'navigate') {
    event.respondWith(fetch(request).catch(async () => (await caches.match(SHELL)) ?? Response.error()));
    return;
  }
  const url = new URL(request.url);
  if (url.origin === location.origin && FILES.has(url.pathname)) {
    event.respondWith(caches.match(url.pathname).then((stored) => stored ?? fetch(request)));
  }
});

self.addEventListener('push', (event) => {
  const { title, body } = event.data?.json() ?? {};
  // One reminder replaces the last, so an unread one does not pile up.
  event.waitUntil(self.registration.showNotification(title || 'nihon-go-fsrs', { body, tag: 'reminder', icon: `${SHELL}icons/icon-192.png` }));
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  event.waitUntil((async () => {
    const windows = await self.clients.matchAll({ type: 'window' });
    if (windows.length) await windows[0].focus();
    else await self.clients.openWindow(SHELL);
  })());
});
