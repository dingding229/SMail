import type { LocationQuery } from 'vue-router';

export type OAuthProvider = 'gmail' | 'outlook';

export interface OAuthCallbackInfo {
  status: 'success' | 'error';
  reason: string;
  message: string;
  accountId: string;
}

export const OAUTH_REASON_MESSAGES: Record<string, string> = {
  access_denied: '您已取消授权，未添加或更新邮箱账户。',
  invalid_state: '授权会话已过期或无效，请在当前浏览器会话中重新发起授权。',
  exchange_failed: '向邮箱服务商换取令牌失败，请稍后重试。',
  identity_failed: '未能获取授权邮箱地址，请检查服务商账号配置。',
  email_mismatch: '授权返回的邮箱与原账户不一致，请使用原邮箱重新授权。',
  connection_failed: '授权成功，但连接邮箱服务器失败，请检查 IMAP/SMTP 权限或网络。',
  unavailable: '管理员尚未配置该服务商的 OAuth 授权，或服务暂不可用。',
};

export function mapOAuthReason(reason: string): string {
  return OAUTH_REASON_MESSAGES[reason] ?? 'OAuth 授权未能完成，请稍后重试。';
}

export function buildOAuthStartUrl(provider: OAuthProvider, accountId?: string): string {
  const base = `/api/v1/oauth/${encodeURIComponent(provider)}/start`;
  if (accountId) {
    return `${base}?accountId=${encodeURIComponent(accountId)}`;
  }
  return base;
}

export function resolveOAuthProvider(providerId?: string | null, email?: string): OAuthProvider {
  if (providerId === 'outlook') return 'outlook';
  if (providerId === 'gmail') return 'gmail';
  const lower = (email ?? '').toLowerCase();
  if (/(outlook|hotmail|live|msn)\./.test(lower)) return 'outlook';
  return 'gmail';
}

function firstQueryValue(val: unknown): string {
  if (Array.isArray(val)) return typeof val[0] === 'string' ? val[0] : '';
  return typeof val === 'string' ? val : '';
}

export function parseOAuthCallback(query: Record<string, unknown>): OAuthCallbackInfo | null {
  const status = firstQueryValue(query.oauth);
  if (status !== 'success' && status !== 'error') {
    return null;
  }
  const reason = firstQueryValue(query.reason);
  const accountId = firstQueryValue(query.accountId);
  if (status === 'success') {
    return {
      status: 'success',
      reason: '',
      message: 'OAuth 授权成功，已更新邮箱账户并开始同步。',
      accountId,
    };
  }
  return {
    status: 'error',
    reason,
    message: mapOAuthReason(reason),
    accountId,
  };
}

export function stripOAuthQuery(
  query: LocationQuery | Record<string, unknown>,
): Record<string, string | string[]> {
  const next: Record<string, string | string[]> = {};
  for (const [k, v] of Object.entries(query)) {
    if (k === 'oauth' || k === 'reason' || k === 'accountId') continue;
    if (typeof v === 'string') {
      next[k] = v;
    } else if (Array.isArray(v)) {
      const cleaned = v.filter((item): item is string => typeof item === 'string');
      if (cleaned.length > 0) next[k] = cleaned;
    }
  }
  return next;
}
