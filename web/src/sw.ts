/// <reference lib="webworker" />
import { classifySwRequest } from './utils/swRules';

declare const self: ServiceWorkerGlobalScope & {
  __WB_MANIFEST: Array<{ url: string; revision: string | null }>;
};

const CACHE_PREFIX = 'smail-shell-';
const MANIFEST = self.__WB_MANIFEST ?? [];
const MANIFEST_TAG = MANIFEST.map((e) => `${e.url}:${e.revision ?? ''}`)
  .join('|')
  .slice(0, 64);
const CACHE_NAME = `${CACHE_PREFIX}${hashString(MANIFEST_TAG)}`;

function hashString(input: string): string {
  let h = 2166136261;
  for (let i = 0; i < input.length; i += 1) {
    h ^= input.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return (h >>> 0).toString(36);
}

self.addEventListener('install', (event) => {
  const urls = Array.from(
    new Set([
      '/',
      '/index.html',
      ...MANIFEST.map((entry) => (entry.url.startsWith('/') ? entry.url : `/${entry.url}`)),
    ]),
  );
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then((cache) => cache.addAll(urls))
      .catch(() => undefined),
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((k) => k.startsWith(CACHE_PREFIX) && k !== CACHE_NAME)
            .map((k) => caches.delete(k)),
        ),
      )
      .then(() => self.clients.claim()),
  );
});

self.addEventListener('message', (event) => {
  if (event.data && event.data.type === 'SKIP_WAITING') {
    void self.skipWaiting();
  }
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  const strategy = classifySwRequest(
    request.url,
    request.method,
    request.mode,
    self.location.origin,
  );

  // /api/* 与非 GET/跨源请求一律不缓存
  if (strategy === 'network-only') {
    return;
  }

  if (strategy === 'navigation-network-first') {
    event.respondWith(
      fetch(request).catch(async () => {
        const cached =
          (await caches.match('/index.html')) ?? (await caches.match('/')) ?? undefined;
        if (cached) return cached;
        return new Response('当前处于离线状态', {
          status: 503,
          headers: { 'Content-Type': 'text/plain; charset=utf-8' },
        });
      }),
    );
    return;
  }

  // 静态资源 cache-first
  event.respondWith(
    caches.match(request).then((cached) => {
      if (cached) return cached;
      return fetch(request).then((response) => {
        if (response.ok && response.type === 'basic') {
          const clone = response.clone();
          void caches.open(CACHE_NAME).then((cache) => cache.put(request, clone));
        }
        return response;
      });
    }),
  );
});

interface PushPayload {
  title?: string;
  body?: string;
  accountLabel?: string;
  from?: string;
  subject?: string;
  messageId?: string;
  count?: number;
}

self.addEventListener('push', (event) => {
  let data: PushPayload = {};
  if (event.data) {
    try {
      data = event.data.json() as PushPayload;
    } catch {
      data = { body: event.data.text() };
    }
  }
  const title = data.title || data.accountLabel || 'SMail 新邮件';
  const body =
    data.body ||
    (data.count && data.count > 1
      ? `${data.count} 封新邮件`
      : [data.from, data.subject].filter(Boolean).join('：') || '您有一封新邮件');
  const url = data.messageId ? `/message/${encodeURIComponent(data.messageId)}` : '/inbox';

  event.waitUntil(
    self.registration.showNotification(title, {
      body,
      icon: '/icons/icon-192.png',
      badge: '/icons/icon-192.png',
      tag: data.messageId ? `smail-msg-${data.messageId}` : 'smail-new-mail',
      data: { url, messageId: data.messageId ?? '' },
    }),
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const targetUrl = (event.notification.data as { url?: string } | undefined)?.url || '/inbox';
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if ('focus' in client) {
          void client.navigate(targetUrl);
          return client.focus();
        }
      }
      return self.clients.openWindow(targetUrl);
    }),
  );
});
