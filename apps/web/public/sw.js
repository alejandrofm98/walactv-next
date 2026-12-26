/* WalacTV service worker: shell/static assets only. Never caches API or media. */
const CACHE_VERSION = 'walactv-shell-v2';
const SHELL_ASSETS = ['/', '/index.html', '/manifest.webmanifest', '/favicon.png', '/favicon.svg', '/logo.png', '/icons.svg'];
const HASHED_ASSET = /-[A-Za-z0-9_-]{8,}\.(?:js|css)$/;

self.addEventListener('install', (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(CACHE_VERSION);
    await Promise.all(SHELL_ASSETS.map(async (asset) => {
      try {
        const response = await fetch(new Request(asset, { cache: 'reload' }));
        if (response.ok) await cache.put(asset, response);
      } catch {
        /* Sin conexión durante la instalación: se completará con peticiones posteriores. */
      }
    }));
    await self.skipWaiting();
  })());
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((key) => key !== CACHE_VERSION).map((key) => caches.delete(key))))
      .then(() => self.clients.claim()),
  );
});

function isCacheableRequest(request) {
  if (request.method !== 'GET') return false;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return false;
  if (url.pathname.startsWith('/api/') || url.pathname === '/healthz' || url.pathname === '/sw.js') return false;
  if (url.pathname.startsWith('/media/')) return false;
  return true;
}

function isVersionedAsset(url) {
  return url.pathname.startsWith('/assets/') || url.pathname.startsWith('/fonts/') || HASHED_ASSET.test(url.pathname);
}

self.addEventListener('fetch', (event) => {
  const request = event.request;
  if (!isCacheableRequest(request)) return;
  const url = new URL(request.url);
  const isNavigation = request.mode === 'navigate';

  if (isNavigation) {
    event.respondWith(
      fetch(request).catch(async () => {
        const cache = await caches.open(CACHE_VERSION);
        return (await cache.match('/index.html')) || (await cache.match('/')) || new Response('Sin conexión', { status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
      }),
    );
    return;
  }

  const isStaticAsset = url.pathname.startsWith('/assets/') || /\.(?:js|css|woff2?|png|svg|ico|webmanifest)$/.test(url.pathname);
  if (!isStaticAsset) return;
  event.respondWith((async () => {
    const cache = await caches.open(CACHE_VERSION);
    if (isVersionedAsset(url)) {
      const cached = await cache.match(request);
      if (cached) return cached;
      try {
        const response = await fetch(request);
        if (response && response.ok) cache.put(request, response.clone()).catch(() => undefined);
        return response;
      } catch {
        return cached || new Response('', { status: 504 });
      }
    }
    try {
      const response = await fetch(request, { cache: 'no-cache' });
      if (response && response.ok) cache.put(request, response.clone()).catch(() => undefined);
      return response;
    } catch {
      const cached = (await cache.match(request)) || (await cache.match(url.pathname));
      return cached || new Response('', { status: 504 });
    }
  })());
});
