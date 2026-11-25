import type { PushSubscriptionInput } from '@/api/client';

export type PushSupportState =
  'supported' | 'insecure_context' | 'unsupported' | 'permission_denied';

export interface PushEnvironment {
  isSecureContext: boolean;
  hasServiceWorker: boolean;
  hasPushManager: boolean;
  hasNotification: boolean;
  permission: NotificationPermission;
  requestPermission: () => Promise<NotificationPermission>;
  getSubscription: () => Promise<PushSubscriptionLike | null>;
  subscribePush: (applicationServerKey: Uint8Array) => Promise<PushSubscriptionLike>;
  getVapidKey: () => Promise<string>;
  registerServer: (input: PushSubscriptionInput) => Promise<void>;
  unregisterServer: (endpoint: string) => Promise<void>;
  updateSetting: (enabled: boolean) => Promise<void>;
  deviceName?: string;
}

export interface PushSubscriptionLike {
  endpoint: string;
  toJSON(): { endpoint?: string; keys?: { p256dh?: string; auth?: string } };
  unsubscribe(): Promise<boolean>;
}

export interface PushToggleResult {
  enabled: boolean;
  state: PushSupportState | 'error';
  message: string;
}

export function urlBase64ToUint8Array(base64String: string): Uint8Array {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(base64);
  const output = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i += 1) {
    output[i] = raw.charCodeAt(i);
  }
  return output;
}

export function detectPushSupport(
  env: Pick<
    PushEnvironment,
    'isSecureContext' | 'hasServiceWorker' | 'hasPushManager' | 'hasNotification' | 'permission'
  >,
): PushSupportState {
  if (!env.isSecureContext) return 'insecure_context';
  if (!env.hasServiceWorker || !env.hasPushManager || !env.hasNotification) return 'unsupported';
  if (env.permission === 'denied') return 'permission_denied';
  return 'supported';
}

export function getPushStateExplanation(state: PushSupportState): string {
  switch (state) {
    case 'insecure_context':
      return '当前页面未使用 HTTPS。PWA 与浏览器推送通知需要通过受信任的 HTTPS 访问（参见部署文档）。';
    case 'unsupported':
      return '当前浏览器不支持 Web Push 推送通知（iOS 请先将 SMail 添加到主屏幕后打开）。';
    case 'permission_denied':
      return '浏览器通知权限已被拒绝，请在浏览器站点设置中重新允许通知后再开启。';
    case 'supported':
      return '新邮件到达时通过浏览器推送通知提醒（多封短时间到达会自动合并）。';
  }
}

/**
 * 推送开关状态机（纯函数 + 依赖注入，便于单测）：
 * - 开启：校验环境 → 请求权限 → 拉取 VAPID 公钥 → 订阅浏览器 PushManager → POST /push/subscriptions → PUT /settings
 * - 关闭：获取当前订阅 → DELETE /push/subscriptions → unsubscribe → PUT /settings
 */
export async function togglePushNotifications(
  nextEnabled: boolean,
  env: PushEnvironment,
): Promise<PushToggleResult> {
  if (!nextEnabled) {
    try {
      const sub = env.hasServiceWorker && env.hasPushManager ? await env.getSubscription() : null;
      if (sub) {
        await env.unregisterServer(sub.endpoint);
        await sub.unsubscribe();
      }
      await env.updateSetting(false);
      return { enabled: false, state: 'supported', message: '已关闭新邮件推送通知' };
    } catch {
      return { enabled: true, state: 'error', message: '取消推送订阅失败，请稍后重试' };
    }
  }

  const support = detectPushSupport(env);
  if (support !== 'supported') {
    return {
      enabled: false,
      state: support,
      message: getPushStateExplanation(support),
    };
  }

  const perm = env.permission === 'granted' ? 'granted' : await env.requestPermission();
  if (perm !== 'granted') {
    return {
      enabled: false,
      state: 'permission_denied',
      message: getPushStateExplanation('permission_denied'),
    };
  }

  try {
    const publicKey = await env.getVapidKey();
    const keyBytes = urlBase64ToUint8Array(publicKey);
    const existing = await env.getSubscription();
    const sub = existing ?? (await env.subscribePush(keyBytes));
    const json = sub.toJSON();
    const endpoint = json.endpoint ?? sub.endpoint;
    const p256dh = json.keys?.p256dh ?? '';
    const auth = json.keys?.auth ?? '';
    if (!endpoint || !p256dh || !auth) {
      throw new Error('Invalid push subscription keys');
    }
    await env.registerServer({
      endpoint,
      keys: { p256dh, auth },
      deviceName: env.deviceName,
    });
    await env.updateSetting(true);
    return { enabled: true, state: 'supported', message: '已开启新邮件推送通知' };
  } catch (err) {
    const msg = err instanceof Error && err.message ? err.message : '开启推送通知失败，请稍后重试';
    return { enabled: false, state: 'error', message: msg };
  }
}
