import { describe, expect, it } from 'vitest';
import {
  buildOAuthStartUrl,
  mapOAuthReason,
  OAUTH_REASON_MESSAGES,
  parseOAuthCallback,
  resolveOAuthProvider,
  stripOAuthQuery,
} from '@/utils/oauth';

describe('OAuth 回调解析、URL 清理与 reason 映射', () => {
  it('覆盖全部 7 个后端 reason 枚举并映射到中文说明', () => {
    const reasons = [
      'access_denied',
      'invalid_state',
      'exchange_failed',
      'identity_failed',
      'email_mismatch',
      'connection_failed',
      'unavailable',
    ];
    for (const r of reasons) {
      expect(OAUTH_REASON_MESSAGES[r]).toBeTruthy();
      expect(mapOAuthReason(r)).toBe(OAUTH_REASON_MESSAGES[r]);
    }
    expect(mapOAuthReason('unknown_code')).toContain('OAuth');
  });

  it('解析 success 与 error 回调参数并清理 URL 查询参数', () => {
    const ok = parseOAuthCallback({ oauth: 'success', accountId: 'acc-123' });
    expect(ok).toEqual({
      status: 'success',
      reason: '',
      message: expect.stringContaining('成功'),
      accountId: 'acc-123',
    });

    const err = parseOAuthCallback({ oauth: 'error', reason: 'email_mismatch' });
    expect(err?.status).toBe('error');
    expect(err?.reason).toBe('email_mismatch');
    expect(err?.message).toBe(OAUTH_REASON_MESSAGES.email_mismatch);

    expect(parseOAuthCallback({ foo: 'bar' })).toBeNull();

    const cleaned = stripOAuthQuery({
      oauth: 'error',
      reason: 'access_denied',
      accountId: 'acc-1',
      keep: 'yes',
    });
    expect(cleaned).toEqual({ keep: 'yes' });
  });

  it('构建顶层授权与重新授权 URL', () => {
    expect(buildOAuthStartUrl('gmail')).toBe('/api/v1/oauth/gmail/start');
    expect(buildOAuthStartUrl('outlook', 'acc-9')).toBe(
      '/api/v1/oauth/outlook/start?accountId=acc-9',
    );
    expect(resolveOAuthProvider('outlook', 'a@outlook.com')).toBe('outlook');
    expect(resolveOAuthProvider(null, 'user@hotmail.com')).toBe('outlook');
    expect(resolveOAuthProvider(null, 'user@gmail.com')).toBe('gmail');
  });
});
