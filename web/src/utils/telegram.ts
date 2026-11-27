export interface TelegramThemeParams {
  bg_color?: string;
  secondary_bg_color?: string;
  section_bg_color?: string;
  text_color?: string;
  hint_color?: string;
  link_color?: string;
  button_color?: string;
  button_text_color?: string;
  destructive_text_color?: string;
}

export interface TelegramWebApp {
  initData: string;
  colorScheme?: 'light' | 'dark';
  themeParams?: TelegramThemeParams;
  ready: () => void;
  expand: () => void;
  onEvent?: (eventType: string, cb: () => void) => void;
  offEvent?: (eventType: string, cb: () => void) => void;
}

declare global {
  interface Window {
    Telegram?: {
      WebApp?: TelegramWebApp;
    };
  }
}

const TELEGRAM_SDK_URL = 'https://telegram.org/js/telegram-web-app.js';

export function getTelegramWebApp(): TelegramWebApp | null {
  if (typeof window === 'undefined') return null;
  return window.Telegram?.WebApp ?? null;
}

export function loadTelegramWebAppSdk(timeoutMs = 5000): Promise<TelegramWebApp | null> {
  const existing = getTelegramWebApp();
  if (existing) return Promise.resolve(existing);
  if (typeof document === 'undefined') return Promise.resolve(null);

  return new Promise((resolve) => {
    let settled = false;
    const done = () => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timer);
      resolve(getTelegramWebApp());
    };

    const timer = window.setTimeout(done, timeoutMs);

    const existingScript = document.querySelector<HTMLScriptElement>(
      `script[src="${TELEGRAM_SDK_URL}"]`,
    );
    if (existingScript) {
      existingScript.addEventListener('load', done, { once: true });
      existingScript.addEventListener('error', done, { once: true });
      return;
    }

    const script = document.createElement('script');
    script.src = TELEGRAM_SDK_URL;
    script.async = true;
    script.addEventListener('load', done, { once: true });
    script.addEventListener('error', done, { once: true });
    document.head.appendChild(script);
  });
}

function isValidCssColor(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    /^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/.test(value.trim())
  );
}

export function buildTelegramThemeVars(themeParams?: TelegramThemeParams): Record<string, string> {
  if (!themeParams) return {};
  const vars: Record<string, string> = {};
  if (isValidCssColor(themeParams.bg_color)) {
    vars['--color-bg-app'] = themeParams.bg_color;
    vars['--color-bg-surface'] = themeParams.bg_color;
  }
  if (isValidCssColor(themeParams.secondary_bg_color)) {
    vars['--color-bg-surface-subtle'] = themeParams.secondary_bg_color;
  } else if (isValidCssColor(themeParams.section_bg_color)) {
    vars['--color-bg-surface-subtle'] = themeParams.section_bg_color;
  }
  if (isValidCssColor(themeParams.text_color)) {
    vars['--color-text-primary'] = themeParams.text_color;
  }
  if (isValidCssColor(themeParams.hint_color)) {
    vars['--color-text-tertiary'] = themeParams.hint_color;
    vars['--color-text-secondary'] = themeParams.hint_color;
  }
  if (isValidCssColor(themeParams.link_color)) {
    vars['--color-brand-text'] = themeParams.link_color;
  }
  if (isValidCssColor(themeParams.button_color)) {
    vars['--color-brand'] = themeParams.button_color;
    vars['--color-brand-hover'] = themeParams.button_color;
  }
  if (isValidCssColor(themeParams.button_text_color)) {
    vars['--color-text-on-brand'] = themeParams.button_text_color;
  }
  return vars;
}

export function getBrowserTimezone(): string {
  try {
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    if (tz && tz.length <= 128) return tz;
  } catch {
    // ignore
  }
  return 'Asia/Shanghai';
}

export function formatBindCountdown(
  expiresAt: string,
  nowMs: number = Date.now(),
): { expired: boolean; label: string; remainingSec: number } {
  const targetMs = Date.parse(expiresAt);
  if (Number.isNaN(targetMs)) {
    return { expired: true, label: '已过期', remainingSec: 0 };
  }
  const diffSec = Math.floor((targetMs - nowMs) / 1000);
  if (diffSec <= 0) {
    return { expired: true, label: '已过期', remainingSec: 0 };
  }
  const mins = Math.floor(diffSec / 60);
  const secs = diffSec % 60;
  const padded = String(secs).padStart(2, '0');
  return {
    expired: false,
    label: mins > 0 ? `${mins} 分 ${padded} 秒后过期` : `${secs} 秒后过期`,
    remainingSec: diffSec,
  };
}

export function mapTelegramError(code?: string, fallback?: string): string {
  switch (code) {
    case 'telegram_unconfigured':
      return '请先配置并保存 Telegram Bot Token';
    case 'telegram_disabled':
      return '请先启用 Telegram 通知';
    case 'telegram_blocked':
      return '代理地址或跳转目标不被允许';
    case 'telegram_auth_failed':
      return 'Bot Token 无效或已被撤销，请检查后重试';
    case 'telegram_connection_failed':
      return '无法连接 Telegram 服务器，请检查网络或代理设置';
    case 'telegram_timeout':
      return '连接 Telegram 服务器超时，请稍后重试';
    case 'telegram_format_error':
      return 'Telegram 上游返回格式异常';
    case 'telegram_rejected':
      return 'Telegram 拒绝了该请求，请稍后重试';
    case 'telegram_poll_conflict':
      return '检测到其他实例正在使用同一 Bot Token 轮询';
    case 'telegram_rate_limited':
      return 'Telegram 接口触发限流，请稍后再试';
    case 'telegram_changed':
      return 'Telegram 设置已变更，请刷新后重试';
    case 'telegram_unavailable':
      return '当前实例未启用 Telegram 小程序（需配置 HTTPS 公网地址）';
    case 'telegram_init_invalid':
      return 'Telegram 身份校验失败或尚未绑定此账号';
    case 'telegram_ticket_invalid':
      return '链接已过期，请回到 Telegram 重新打开';
    case 'not_found':
      return '邮件不存在或已被移动';
    case 'ai_disabled':
      return 'AI 总结功能未启用';
    case 'ai_busy':
      return 'AI 正忙，请稍后再试';
    case 'translation_disabled':
      return '邮件翻译功能未启用';
    default:
      return fallback || '请求失败，请稍后重试';
  }
}
