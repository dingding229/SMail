import { describe, expect, it } from 'vitest';
import { formatFileSize, formatMailDate } from '@/utils/date';

describe('formatMailDate', () => {
  // 2026-11-26 为周四
  const now = new Date(2026, 10, 26, 18, 30, 0);

  it('今天显示 HH:mm', () => {
    const today = new Date(2026, 10, 26, 9, 5, 0).toISOString();
    expect(formatMailDate(today, now)).toBe('09:05');
  });

  it('昨天显示 昨天', () => {
    const yesterday = new Date(2026, 10, 25, 22, 0, 0).toISOString();
    expect(formatMailDate(yesterday, now)).toBe('昨天');
  });

  it('本周内更早日期显示周几', () => {
    const tuesday = new Date(2026, 10, 24, 10, 0, 0).toISOString();
    expect(formatMailDate(tuesday, now)).toBe('周二');
  });

  it('同年更早显示 MM-DD，跨年显示 YYYY-MM-DD', () => {
    const earlierThisYear = new Date(2026, 9, 8, 12, 0, 0).toISOString();
    expect(formatMailDate(earlierThisYear, now)).toBe('10-08');

    const lastYear = new Date(2025, 11, 3, 12, 0, 0).toISOString();
    expect(formatMailDate(lastYear, now)).toBe('2025-12-03');
  });
});

describe('formatFileSize', () => {
  it('格式化字节、KB 与 MB', () => {
    expect(formatFileSize(512)).toBe('512 B');
    expect(formatFileSize(2048)).toBe('2 KB');
    expect(formatFileSize(1.5 * 1024 * 1024)).toBe('1.5 MB');
  });
});
