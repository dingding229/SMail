export type SwRouteStrategy = 'network-only' | 'navigation-network-first' | 'static-cache-first';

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
