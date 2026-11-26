import type { MessageSummary } from '@/api/client';

export type DateGroupKey = 'today' | 'yesterday' | 'thisWeek' | 'thisMonth' | 'earlier';

export interface MessageDateGroup {
  key: DateGroupKey;
  label: string;
  items: MessageSummary[];
}

const GROUP_ORDER: Array<{ key: DateGroupKey; label: string }> = [
  { key: 'today', label: '今天' },
  { key: 'yesterday', label: '昨天' },
  { key: 'thisWeek', label: '本周' },
  { key: 'thisMonth', label: '本月' },
  { key: 'earlier', label: '更早' },
];

function startOfLocalDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

function startOfLocalWeekMonday(d: Date): Date {
  const day = startOfLocalDay(d);
  const dow = (day.getDay() + 6) % 7; // Monday = 0, Sunday = 6
  day.setDate(day.getDate() - dow);
  return day;
}

/**
 * 按用户本地时区将邮件日期归入：今天 / 昨天 / 本周 / 本月 / 更早
 */
export function getDateGroupKey(isoDate: string, now = new Date()): DateGroupKey {
  const target = new Date(isoDate);
  if (Number.isNaN(target.getTime())) return 'earlier';

  const todayStart = startOfLocalDay(now);
  const targetDay = startOfLocalDay(target);
  const diffDays = Math.round((todayStart.getTime() - targetDay.getTime()) / 86_400_000);

  if (diffDays <= 0) return 'today';
  if (diffDays === 1) return 'yesterday';

  const weekStart = startOfLocalWeekMonday(now);
  if (targetDay.getTime() >= weekStart.getTime()) {
    return 'thisWeek';
  }

  if (
    targetDay.getFullYear() === todayStart.getFullYear() &&
    targetDay.getMonth() === todayStart.getMonth()
  ) {
    return 'thisMonth';
  }

  return 'earlier';
}

export function groupMessagesByDate(items: MessageSummary[], now = new Date()): MessageDateGroup[] {
  const buckets = new Map<DateGroupKey, MessageSummary[]>();
  for (const item of items) {
    const key = getDateGroupKey(item.date, now);
    const list = buckets.get(key);
    if (list) list.push(item);
    else buckets.set(key, [item]);
  }
  const result: MessageDateGroup[] = [];
  for (const def of GROUP_ORDER) {
    const list = buckets.get(def.key);
    if (list && list.length > 0) {
      result.push({ key: def.key, label: def.label, items: list });
    }
  }
  return result;
}
