import { describe, expect, it } from 'vitest';
import { classifySwRequest } from '@/utils/swRules';

const ORIGIN = 'https://mail.example.com';

describe('Service Worker 路由规则', () => {
  it('/api/* 请求一律走 network-only，绝不缓存', () => {
    expect(classifySwRequest(`${ORIGIN}/api/v1/messages`, 'GET', 'cors', ORIGIN)).toBe(
      'network-only',
    );
    expect(classifySwRequest(`${ORIGIN}/api/v1/events`, 'GET', 'cors', ORIGIN)).toBe(
      'network-only',
    );
    expect(classifySwRequest(`${ORIGIN}/api/v1/settings`, 'PUT', 'cors', ORIGIN)).toBe(
      'network-only',
    );
    expect(classifySwRequest(`${ORIGIN}/api`, 'GET', 'navigate', ORIGIN)).toBe('network-only');
  });

  it('SPA 导航走 network-first（离线回落缓存壳）', () => {
    expect(classifySwRequest(`${ORIGIN}/inbox`, 'GET', 'navigate', ORIGIN)).toBe(
      'navigation-network-first',
    );
    expect(classifySwRequest(`${ORIGIN}/settings`, 'GET', 'navigate', ORIGIN)).toBe(
      'navigation-network-first',
    );
  });

  it('同源静态资源走 static-cache-first，跨源与非 GET 不缓存', () => {
    expect(classifySwRequest(`${ORIGIN}/assets/index.js`, 'GET', 'no-cors', ORIGIN)).toBe(
      'static-cache-first',
    );
    expect(classifySwRequest('https://cdn.other.com/a.png', 'GET', 'no-cors', ORIGIN)).toBe(
      'network-only',
    );
    expect(classifySwRequest(`${ORIGIN}/inbox`, 'POST', 'cors', ORIGIN)).toBe('network-only');
  });
});
