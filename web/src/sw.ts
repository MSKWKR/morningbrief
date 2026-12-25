/// <reference lib="webworker" />
import { cleanupOutdatedCaches, precacheAndRoute } from 'workbox-precaching'
import { registerRoute } from 'workbox-routing'
import { NetworkFirst } from 'workbox-strategies'

declare let self: ServiceWorkerGlobalScope & {
  __WB_MANIFEST: Array<{ url: string; revision: string | null }>
}

cleanupOutdatedCaches()
precacheAndRoute(self.__WB_MANIFEST)

// Cache brief API responses for offline morning reading.
registerRoute(
  ({ url }) => url.pathname.startsWith('/api/brief') || url.pathname === '/api/me',
  new NetworkFirst({
    cacheName: 'moku-api-cache',
    networkTimeoutSeconds: 4,
  }),
)

interface PushData {
  title?: string
  body?: string
  url?: string
  tag?: string
}

self.addEventListener('push', (event) => {
  let payload: PushData = { title: 'moku', body: 'Your morning brief is ready.', url: '/' }
  if (event.data) {
    try {
      payload = { ...payload, ...(event.data.json() as PushData) }
    } catch {
      payload.body = event.data.text()
    }
  }
  event.waitUntil(
    self.registration.showNotification(payload.title || 'moku', {
      body: payload.body,
      icon: './icon-192.png',
      badge: './icon-192.png',
      tag: payload.tag || 'moku-morning',
      data: { url: payload.url || '/' },
    }),
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const rawUrl = (event.notification.data as { url?: string } | undefined)?.url
  const targetUrl =
    typeof rawUrl === 'string' && rawUrl.startsWith('/') && !rawUrl.startsWith('//') ? rawUrl : '/'
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if ('focus' in client) {
          return client.focus()
        }
      }
      return self.clients.openWindow(targetUrl)
    }),
  )
})
