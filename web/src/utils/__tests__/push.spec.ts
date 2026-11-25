import { describe, expect, it, vi } from 'vitest';
import {
  detectPushSupport,
  togglePushNotifications,
  type PushEnvironment,
  type PushSubscriptionLike,
} from '@/utils/push';

function createBaseEnv(overrides: Partial<PushEnvironment> = {}): PushEnvironment {
  const fakeSub: PushSubscriptionLike = {
    endpoint: 'https://push.example.com/sub/123',
    toJSON: () => ({
      endpoint: 'https://push.example.com/sub/123',
      keys: { p256dh: 'p256dh-key', auth: 'auth-key' },
    }),
    unsubscribe: vi.fn().mockResolvedValue(true),
  };

  return {
    isSecureContext: true,
    hasServiceWorker: true,
    hasPushManager: true,
    hasNotification: true,
    permission: 'default',
    requestPermission: vi.fn().mockResolvedValue('granted'),
    getSubscription: vi.fn().mockResolvedValue(null),
    subscribePush: vi.fn().mockResolvedValue(fakeSub),
    getVapidKey: vi.fn().mockResolvedValue('BEl62iUYgUivxIkv69yViEuiBIa-Ib9-SkvMeAtA3LFg'),
    registerServer: vi.fn().mockResolvedValue(undefined),
    unregisterServer: vi.fn().mockResolvedValue(undefined),
    updateSetting: vi.fn().mockResolvedValue(undefined),
    deviceName: 'TestBrowser',
    ...overrides,
  };
}

describe('推送通知开关状态机', () => {
  it('非 HTTPS 上下文直接拒绝开启并给出明确说明', async () => {
    const env = createBaseEnv({ isSecureContext: false });
    expect(detectPushSupport(env)).toBe('insecure_context');
    const res = await togglePushNotifications(true, env);
    expect(res.enabled).toBe(false);
    expect(res.state).toBe('insecure_context');
    expect(res.message).toContain('HTTPS');
    expect(env.registerServer).not.toHaveBeenCalled();
  });

  it('权限被拒绝时保持关闭状态并提示用户', async () => {
    const env = createBaseEnv({
      permission: 'default',
      requestPermission: vi.fn().mockResolvedValue('denied'),
    });
    const res = await togglePushNotifications(true, env);
    expect(res.enabled).toBe(false);
    expect(res.state).toBe('permission_denied');
    expect(res.message).toContain('拒绝');
    expect(env.registerServer).not.toHaveBeenCalled();
    expect(env.updateSetting).not.toHaveBeenCalled();
  });

  it('开启时依次申请权限、获取 VAPID 公钥、订阅浏览器并注册到后端与设置', async () => {
    const env = createBaseEnv();
    const res = await togglePushNotifications(true, env);
    expect(res.enabled).toBe(true);
    expect(res.state).toBe('supported');
    expect(env.requestPermission).toHaveBeenCalledTimes(1);
    expect(env.getVapidKey).toHaveBeenCalledTimes(1);
    expect(env.subscribePush).toHaveBeenCalledTimes(1);
    expect(env.registerServer).toHaveBeenCalledWith({
      endpoint: 'https://push.example.com/sub/123',
      keys: { p256dh: 'p256dh-key', auth: 'auth-key' },
      deviceName: 'TestBrowser',
    });
    expect(env.updateSetting).toHaveBeenCalledWith(true);
  });

  it('关闭时注销后端订阅、取消浏览器订阅并更新设置', async () => {
    const unsub = vi.fn().mockResolvedValue(true);
    const existing: PushSubscriptionLike = {
      endpoint: 'https://push.example.com/sub/old',
      toJSON: () => ({ endpoint: 'https://push.example.com/sub/old' }),
      unsubscribe: unsub,
    };
    const env = createBaseEnv({
      getSubscription: vi.fn().mockResolvedValue(existing),
    });

    const res = await togglePushNotifications(false, env);
    expect(res.enabled).toBe(false);
    expect(env.unregisterServer).toHaveBeenCalledWith('https://push.example.com/sub/old');
    expect(unsub).toHaveBeenCalledTimes(1);
    expect(env.updateSetting).toHaveBeenCalledWith(false);
  });
});
