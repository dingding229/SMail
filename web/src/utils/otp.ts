/**
 * 验证码复制规则：
 * 1. 字母前缀 + 连字符 + 数字（如 G-482913）→ 只复制数字部分（482913）
 * 2. 空格或连字符分组的纯数字（如 482-913、482 913）→ 去掉分隔符（482913）
 * 3. 其他情况 → 原样复制
 */
export function formatOtpForCopy(rawCode: string): string {
  const code = rawCode.trim();
  const alphaPrefixMatch = code.match(/^[A-Za-z]+-(\d+)$/);
  if (alphaPrefixMatch?.[1]) {
    return alphaPrefixMatch[1];
  }
  if (/^\d+(?:[\s-]+\d+)+$/.test(code)) {
    return code.replace(/[\s-]+/g, '');
  }
  return code;
}

export async function copyOtpCode(
  rawCode: string,
  fallbackEl?: HTMLElement | null,
): Promise<string> {
  const text = formatOtpForCopy(rawCode);
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return text;
    } catch {
      // fall through to selection fallback
    }
  }
  if (typeof document !== 'undefined') {
    if (fallbackEl && typeof window !== 'undefined' && window.getSelection) {
      const range = document.createRange();
      range.selectNodeContents(fallbackEl);
      const sel = window.getSelection();
      sel?.removeAllRanges();
      sel?.addRange(range);
      try {
        document.execCommand('copy');
      } catch {
        // ignore
      }
    }
  }
  return text;
}

export interface OtpCountdown {
  expired: boolean;
  remainingSeconds: number;
  label: string;
}

export function isLowConfidenceOtp(confidence?: number): boolean {
  return typeof confidence === 'number' && confidence < 0.6;
}

export function getOtpCountdown(expiresAt?: string, nowMs = Date.now()): OtpCountdown {
  if (!expiresAt) {
    return { expired: false, remainingSeconds: 0, label: '' };
  }
  const expMs = Date.parse(expiresAt);
  if (!Number.isFinite(expMs)) {
    return { expired: true, remainingSeconds: 0, label: '可能已过期' };
  }
  const diffSec = Math.floor((expMs - nowMs) / 1000);
  if (diffSec <= 0) {
    return { expired: true, remainingSeconds: 0, label: '可能已过期' };
  }
  if (diffSec < 60) {
    return { expired: false, remainingSeconds: diffSec, label: `${diffSec} 秒后过期` };
  }
  const mins = Math.ceil(diffSec / 60);
  return { expired: false, remainingSeconds: diffSec, label: `${mins} 分钟后过期` };
}

const DISMISSED_KEY = 'smail-dismissed-otp-ids';

export function createOtpDismissTracker() {
  const dismissed = new Set<string>();
  try {
    const raw = sessionStorage.getItem(DISMISSED_KEY);
    if (raw) {
      for (const id of JSON.parse(raw) as string[]) {
        if (typeof id === 'string') dismissed.add(id);
      }
    }
  } catch {
    // ignore storage errors
  }

  function dismiss(messageId: string): void {
    dismissed.add(messageId);
    try {
      sessionStorage.setItem(DISMISSED_KEY, JSON.stringify(Array.from(dismissed).slice(-50)));
    } catch {
      // ignore
    }
  }

  function isDismissed(messageId: string): boolean {
    return dismissed.has(messageId);
  }

  function clear(): void {
    dismissed.clear();
    try {
      sessionStorage.removeItem(DISMISSED_KEY);
    } catch {
      // ignore
    }
  }

  return { dismiss, isDismissed, clear };
}
