// Shows Web Push notifications from the laptop and opens the app when one is
// tapped. It caches nothing: the app needs the laptop to be reachable anyway.
self.addEventListener('push', event => {
  let message = {};
  try { message = event.data ? event.data.json() : {}; } catch {}
  event.waitUntil((async () => {
    const windows = await clients.matchAll({ type: 'window', includeUncontrolled: true });
    if (windows.some(client => client.visibilityState === 'visible' && client.focused)) return;
    await self.registration.showNotification(message.title || 'Hot Cross Buns', {
      body: message.body || 'Open Hot Cross Buns to see what changed.', tag: message.tag, icon: '/icon-192.png', badge: '/icon-192.png', data: { url: '/' },
    });
  })());
});
self.addEventListener('notificationclick', event => {
  event.notification.close();
  event.waitUntil((async () => {
    const windows = await clients.matchAll({ type: 'window', includeUncontrolled: true });
    const open = windows.find(client => new URL(client.url).origin === self.location.origin);
    if (open) return open.focus();
    return clients.openWindow('/');
  })());
});
