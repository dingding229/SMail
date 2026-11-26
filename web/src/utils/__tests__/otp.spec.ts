import { beforeEach, describe, expect, it } from 'vitest';
import { createOtpDismissTracker, formatOtpForCopy, getOtpCountdown } from '@/utils/otp';

describe('验证码复制规则、倒计时与关闭记忆', () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  it('按规则清洗待复制的验证码文本', () => {
    expect(formatOtpForCopy('G-482913')).toBe('482913');
    expect(formatOtpForCopy('  G-901234  ')).toBe('901234');
    expect(formatOtpForCopy('482-913')).toBe('482913');
    expect(formatOtpForCopy('482 913')).toBe('482913');
    expect(formatOtpForCopy('12 34 56')).toBe('123456');
    expect(formatOtpForCopy('884210')).toBe('884210');
    expect(formatOtpForCopy('AB12CD')).toBe('AB12CD');
  });

  it('正确计算倒计时与过期状态', () => {
    const now = Date.parse('2026-11-26T10:00:00Z');
    expect(getOtpCountdown('2026-11-26T10:05:00Z', now)).toEqual({
      expired: false,
      remainingSeconds: 300,
      label: '5 分钟后过期',
    });
    expect(getOtpCountdown('2026-11-26T10:00:42Z', now)).toEqual({
      expired: false,
      remainingSeconds: 42,
      label: '42 秒后过期',
    });
    expect(getOtpCountdown('2026-11-26T09:59:59Z', now)).toEqual({
      expired: true,
      remainingSeconds: 0,
      label: '可能已过期',
    });
    expect(getOtpCountdown(undefined, now)).toEqual({
      expired: false,
      remainingSeconds: 0,
      label: '',
    });
  });

  it('同一封验证码邮件手动关闭后在当前会话不再弹出', () => {
    const tracker1 = createOtpDismissTracker();
    expect(tracker1.isDismissed('msg-otp-1')).toBe(false);
    tracker1.dismiss('msg-otp-1');
    expect(tracker1.isDismissed('msg-otp-1')).toBe(true);

    // 重新构造实例（模拟组件重建或路由往返），仍记住已关闭
    const tracker2 = createOtpDismissTracker();
    expect(tracker2.isDismissed('msg-otp-1')).toBe(true);
    expect(tracker2.isDismissed('msg-otp-2')).toBe(false);

    tracker2.clear();
    expect(tracker2.isDismissed('msg-otp-1')).toBe(false);
  });
});
