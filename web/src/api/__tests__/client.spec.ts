import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  apiRequest,
  backupsApi,
  getCsrfToken,
  setCsrfToken,
  setUnauthorizedHandler,
} from '@/api/client';

describe('apiRequest', () => {
  const fetchMock = vi.fn();

  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
    setCsrfToken(null);
    setUnauthorizedHandler(null);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    fetchMock.mockReset();
  });

  it('在写操作时自动携带内存中的 X-CSRF-Token 且使用 same-origin credentials', async () => {
    setCsrfToken('csrf-secret-123');
    fetchMock.mockResolvedValueOnce(
      new Response(null, {
        status: 204,
      }),
    );

    await apiRequest('/auth/logout', { method: 'POST' });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/v1/auth/logout');
    expect(init.credentials).toBe('same-origin');
    expect((init.headers as Record<string, string>)['X-CSRF-Token']).toBe('csrf-secret-123');
  });

  it('GET 请求不附加 X-CSRF-Token', async () => {
    setCsrfToken('csrf-secret-123');
    fetchMock.mockResolvedValueOnce(
      new Response(JSON.stringify({ initialized: true }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    const data = await apiRequest<{ initialized: boolean }>('/setup');
    expect(data.initialized).toBe(true);
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect((init.headers as Record<string, string>)['X-CSRF-Token']).toBeUndefined();
  });

  it('收到 401 时清空 CSRF 令牌并触发未授权回调', async () => {
    setCsrfToken('old-token');
    const onUnauthorized = vi.fn();
    setUnauthorizedHandler(onUnauthorized);

    fetchMock.mockResolvedValueOnce(
      new Response(JSON.stringify({ code: 'unauthorized', message: '未登录' }), {
        status: 401,
        headers: { 'Content-Type': 'application/json' },
      }),
    );

    await expect(apiRequest('/accounts')).rejects.toMatchObject({
      status: 401,
      code: 'unauthorized',
      message: '未登录',
    });
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(getCsrfToken()).toBeNull();
  });

  it('当前密码 403 不清空 CSRF 或触发未授权回调', async () => {
    setCsrfToken('active-token');
    const onUnauthorized = vi.fn();
    setUnauthorizedHandler(onUnauthorized);
    fetchMock.mockResolvedValueOnce(
      new Response(JSON.stringify({ code: 'current_password_invalid', message: '当前密码错误' }), {
        status: 403,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    await expect(apiRequest('/settings/profile', { method: 'PUT' })).rejects.toMatchObject({
      status: 403,
      code: 'current_password_invalid',
      message: '当前密码错误',
    });
    expect(onUnauthorized).not.toHaveBeenCalled();
    expect(getCsrfToken()).toBe('active-token');
  });

  it('恢复上传 XHR 将当前密码 403 留给对话框，只在 401 时通知会话失效', async () => {
    setCsrfToken('active-token');
    const onUnauthorized = vi.fn();
    setUnauthorizedHandler(onUnauthorized);
    let status = 403;
    class FakeXHR {
      status = status;
      responseText = JSON.stringify(
        status === 403
          ? { code: 'current_password_invalid', message: '当前密码错误' }
          : { code: 'unauthorized', message: '请重新登录' },
      );
      upload = {};
      onload: (() => void) | null = null;
      open = vi.fn();
      setRequestHeader = vi.fn();
      getResponseHeader = vi.fn().mockReturnValue(null);
      send() {
        this.onload?.();
      }
    }
    vi.stubGlobal('XMLHttpRequest', FakeXHR);
    const input = {
      currentPassword: 'fake-current-password',
      passphrase: 'fake-passphrase',
      file: new File(['encrypted'], 'test.smailbak'),
    };
    await expect(backupsApi.restore(input)).rejects.toMatchObject({
      status: 403,
      code: 'current_password_invalid',
      message: '当前密码错误',
    });
    expect(onUnauthorized).not.toHaveBeenCalled();
    expect(getCsrfToken()).toBe('active-token');

    status = 401;
    await expect(backupsApi.restore(input)).rejects.toMatchObject({
      status: 401,
      code: 'unauthorized',
    });
    expect(onUnauthorized).toHaveBeenCalledOnce();
    expect(getCsrfToken()).toBeNull();
  });

  it('收到 429 时解析 Retry-After 响应头', async () => {
    fetchMock.mockResolvedValueOnce(
      new Response(JSON.stringify({ code: 'rate_limited', message: '请稍后重试' }), {
        status: 429,
        headers: {
          'Content-Type': 'application/json',
          'Retry-After': '45',
        },
      }),
    );

    try {
      await apiRequest('/auth/login', {
        method: 'POST',
        body: { password: 'bad' },
        skipAuthRedirect: true,
      });
      expect.unreachable('should throw');
    } catch (err) {
      expect(err).toBeInstanceOf(ApiError);
      expect((err as ApiError).status).toBe(429);
      expect((err as ApiError).retryAfter).toBe(45);
    }
  });
});
