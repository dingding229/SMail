import { describe, expect, it } from 'vitest';
import type { MessageSummary } from '@/api/client';
import { getDateGroupKey, groupMessagesByDate } from '@/utils/listGroups';

function makeMsg(id: string, date: string): MessageSummary {
  return {
    id,
    accountId: 'acc-1',
    folderId: 'f-inbox',
    subject: `主题 ${id}`,
    from: { name: 'Tester', address: 'tester@example.com' },
    date,
    snippet: '',
    flags: { seen: false, flagged: false, answered: false, draft: false },
    hasAttachments: false,
  };
}

describe('邮件列表时间分组边界', () => {
  // 2026-11-26 为周四
  const nowThursday = new Date(2026, 10, 26, 15, 30, 0);

  it('正确划分今天、昨天、本周、本月与更早', () => {
    expect(getDateGroupKey(new Date(2026, 10, 26, 0, 0, 1).toISOString(), nowThursday)).toBe(
      'today',
    );
    expect(getDateGroupKey(new Date(2026, 10, 25, 23, 59, 59).toISOString(), nowThursday)).toBe(
      'yesterday',
    );
    // 周一（11-23）属于本周
    expect(getDateGroupKey(new Date(2026, 10, 23, 9, 0, 0).toISOString(), nowThursday)).toBe(
      'thisWeek',
    );
    // 上周日（11-22）属于本月
    expect(getDateGroupKey(new Date(2026, 10, 22, 23, 59, 59).toISOString(), nowThursday)).toBe(
      'thisMonth',
    );
    // 上月（10-31）属于更早
    expect(getDateGroupKey(new Date(2026, 9, 31, 23, 59, 59).toISOString(), nowThursday)).toBe(
      'earlier',
    );
  });

  it('周一时昨天（周日）仍归入昨天，跨周更早归入本月或更早', () => {
    // 2026-11-23 为周一
    const nowMonday = new Date(2026, 10, 23, 10, 0, 0);
    expect(getDateGroupKey(new Date(2026, 10, 22, 22, 0, 0).toISOString(), nowMonday)).toBe(
      'yesterday',
    );
    expect(getDateGroupKey(new Date(2026, 10, 21, 12, 0, 0).toISOString(), nowMonday)).toBe(
      'thisMonth',
    );
  });

  it('正确解析带时区偏移的 ISO 时间并保持输入顺序分组', () => {
    const items = [
      makeMsg('1', new Date(2026, 10, 26, 10, 0, 0).toISOString()),
      makeMsg('2', new Date(2026, 10, 25, 18, 0, 0).toISOString()),
      makeMsg('3', new Date(2026, 10, 24, 8, 0, 0).toISOString()),
      makeMsg('4', new Date(2026, 10, 5, 8, 0, 0).toISOString()),
      makeMsg('5', '2025-12-31T23:59:59+08:00'),
      makeMsg('6', 'invalid-date'),
    ];

    const groups = groupMessagesByDate(items, nowThursday);
    expect(
      groups.map((g) => ({ key: g.key, label: g.label, ids: g.items.map((x) => x.id) })),
    ).toEqual([
      { key: 'today', label: '今天', ids: ['1'] },
      { key: 'yesterday', label: '昨天', ids: ['2'] },
      { key: 'thisWeek', label: '本周', ids: ['3'] },
      { key: 'thisMonth', label: '本月', ids: ['4'] },
      { key: 'earlier', label: '更早', ids: ['5', '6'] },
    ]);
  });
});
