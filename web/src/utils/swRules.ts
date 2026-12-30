type SwRouteStrategy = 'network-only' | 'navigation-network-first' | 'static-cache-first';

/**
 * 判断 Service Worker 对请求的路由策略：
 * - 非 GET 或跨源请求：network-only（不拦截）
 * - /api/* 请求：一律 network-only，绝不缓存
 * - SPA 导航请求（mode === 'navigate'）：network-first，离线回落到缓存的 /index.html
 * - 其他同源静态资源：cache-first
 */
export function classifySwRequest(
  requestUrl: string,
  method: string,
  mode: string,
  origin: string,
): SwRouteStrategy {
  if (method.toUpperCase() !== 'GET') {
    return 'network-only';
  }
  let parsed: URL;
  try {
    parsed = new URL(requestUrl, origin);
  } catch {
    return 'network-only';
  }
  if (parsed.origin !== origin) {
    return 'network-only';
  }
  if (parsed.pathname === '/api' || parsed.pathname.startsWith('/api/')) {
    return 'network-only';
  }
  if (mode === 'navigate') {
    return 'navigation-network-first';
  }
  return 'static-cache-first';
}

interface SwManifestEntry {
  url: string;
  revision?: string | null;
}

/**
 * 对完整 precache 清单计算稳定双 32 位 FNV-1a 哈希，避免截断前缀导致不同版本共享同一缓存名。
 */
export function computeManifestCacheName(
  entries: ReadonlyArray<SwManifestEntry>,
  prefix = 'smail-shell-',
): string {
  const fullTag = entries
    .map((e) => `${e.url}:${e.revision ?? ''}`)
    .sort()
    .join('|');
  let h1 = 0x811c9dc5;
  let h2 = 0x9e3779b9;
  for (let i = 0; i < fullTag.length; i += 1) {
    const ch = fullTag.charCodeAt(i);
    h1 ^= ch;
    h1 = Math.imul(h1, 0x01000193);
    h2 ^= ch + (i & 0xff);
    h2 = Math.imul(h2, 0x85ebca6b);
  }
  return `${prefix}${(h1 >>> 0).toString(36)}-${(h2 >>> 0).toString(36)}`;
}
