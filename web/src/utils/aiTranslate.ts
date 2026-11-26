import type { TranslationEngine } from '@/api/client';

export const TRANSLATION_ENGINE_OPTIONS: Array<{ value: TranslationEngine; label: string }> = [
  { value: 'google', label: 'Google' },
  { value: 'bing', label: 'Bing' },
  { value: 'mymemory', label: 'MyMemory' },
  { value: 'deepl', label: 'DeepL' },
  { value: 'ai', label: 'AI 模型' },
];

export const TRANSLATION_LANG_OPTIONS: Array<{ value: string; label: string }> = [
  { value: 'auto', label: '跟随设置默认' },
  { value: 'zh-CN', label: '简体中文 (zh-CN)' },
  { value: 'zh-TW', label: '繁體中文 (zh-TW)' },
  { value: 'en', label: 'English (en)' },
  { value: 'ja', label: '日本語 (ja)' },
  { value: 'ko', label: '한국어 (ko)' },
  { value: 'fr', label: 'Français (fr)' },
  { value: 'de', label: 'Deutsch (de)' },
  { value: 'es', label: 'Español (es)' },
];

/**
 * 严格校验外部链接协议：仅允许 http: 或 https:，拒绝 javascript:、data:、file: 等协议。
 */
export function isSafeHttpUrl(rawUrl: string | undefined | null): boolean {
  if (!rawUrl) return false;
  try {
    const parsed = new URL(rawUrl.trim());
    return parsed.protocol === 'http:' || parsed.protocol === 'https:';
  } catch {
    return false;
  }
}

/**
 * 按 OpenAPI 契约映射翻译与 AI 错误码为清晰中文提示。
 */
export function mapAITranslateError(code?: string, fallbackMessage?: string): string {
  switch (code) {
    case 'translation_disabled':
      return '当前翻译引擎未启用，请先在设置中启用';
    case 'ai_disabled':
      return '请先在设置中配置 AI';
    case 'ai_busy':
      return 'AI 正忙，请稍后再试';
    case 'translation_quota_exceeded':
      return '已超出今日翻译字符上限，请明日再试或在设置中调整配额';
    case 'upstream_rate_limited':
      return '上游服务触发限流或额度不足，请稍后再试';
    case 'upstream_auth_failed':
      return '上游鉴权失败，请检查密钥配置是否正确';
    case 'upstream_connection_failed':
      return '上游连接失败，请检查网络或服务地址';
    case 'upstream_timeout':
      return '上游请求超时，请稍后重试';
    case 'upstream_format_error':
      return '上游响应格式错误，未能解析结果';
    case 'upstream_blocked':
      return '目标地址被安全策略拦截（访问内网需在设置中显式允许）';
    case 'invalid_input':
      return fallbackMessage || '请求参数无效或内容超出长度限制';
    default:
      return fallbackMessage || '请求失败，请稍后重试';
  }
}
