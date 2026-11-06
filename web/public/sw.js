// 9router-go Service Worker
// The cache is keyed by the version in the registration URL, so an upgrade
// lands in a new cache and the previous one is dropped on activate. A fixed
// name would keep serving the old bundle beside a new shell, which is the
// stale-dashboard bug this replaces.
const registrationVersion = new URL(self.location.href).searchParams.get('v')
const CACHE_NAME = registrationVersion
  ? `9router-go-static-${registrationVersion}`
  : '9router-go-static-v2'

self.addEventListener('install', () => {
  self.skipWaiting()
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    clients.claim().then(() => {
      // Clean up old caches if any
      return caches.keys().then((keys) => {
        return Promise.all(
          keys
            .filter((key) => key !== CACHE_NAME)
            .map((key) => caches.delete(key))
        )
      })
    })
  )
})

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url)

  // Never intercept non-GET requests or backend proxy / API / SSE routes
  if (
    event.request.method !== 'GET' ||
    url.pathname.startsWith('/api') ||
    url.pathname.startsWith('/v1') ||
    url.pathname.startsWith('/usage') ||
    url.pathname.startsWith('/translator') ||
    url.pathname.startsWith('/debug')
  ) {
    return
  }

  // Network-first passthrough for app shell and assets
  event.respondWith(
    fetch(event.request)
      .then(async (response) => {
        // Only cache complete, same-origin GETs. A partial or opaque response
        // would answer offline with a half asset, and the gateway is the only
        // origin this dashboard ever loads from.
        if (response.ok && url.origin === self.location.origin) {
          const cache = await caches.open(CACHE_NAME)
          await cache.put(event.request, response.clone())
        }
        return response
      })
      .catch(async () => {
        // `ignoreSearch` is what makes the fallback work at all: the app shell
        // is requested with the version query this file is registered under,
        // and a strict match would never find the entry it stored.
        const cached = await caches.match(event.request, { ignoreSearch: true })
        if (cached) return cached
        // If navigating offline, return cached index
        if (event.request.mode === 'navigate') {
          const indexCached = await caches.match('/', { ignoreSearch: true })
          if (indexCached) return indexCached
        }
        return new Response('Network error or server daemon offline', {
          status: 503,
          statusText: 'Service Unavailable',
          headers: { 'Content-Type': 'text/plain; charset=utf-8' },
        })
      })
  )
})

self.addEventListener('push', (event) => {
  if (event.data) {
    try {
      const data = event.data.json()
      const options = {
        body: data.body,
        icon: data.icon || '/favicon.svg',
        badge: '/favicon.svg',
        vibrate: [100, 50, 100],
        data: {
          dateOfArrival: Date.now(),
          primaryKey: '2',
        },
      }
      event.waitUntil(self.registration.showNotification(data.title, options))
    } catch (e) {
      console.error('Error showing notification in sw.js:', e)
    }
  }
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  event.waitUntil(clients.openWindow('/'))
})
