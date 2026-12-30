const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'] as const;

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

/**
 * 邮件列表时间格式化（四档：今天 / 昨天 / 本周 / 更早）
 */
export function formatMailDate(isoString: string, now: Date = new Date()): string {
  const date = new Date(isoString);
  if (Number.isNaN(date.getTime())) return '';

  const todayStart = startOfDay(now);
  const dateStart = startOfDay(date);
  const diffDays = Math.round((todayStart.getTime() - dateStart.getTime()) / 86400000);

  if (diffDays === 0) {
    return `${pad2(date.getHours())}:${pad2(date.getMinutes())}`;
  }
  if (diffDays === 1) {
    return '昨天';
  }

  // 本周（以周一为一周起点，且在过去 6 天内）
  const todayDow = (now.getDay() + 6) % 7; // 周一=0 .. 周日=6
  if (diffDays > 1 && diffDays <= todayDow) {
    return WEEKDAYS[date.getDay()] ?? '';
  }

  if (date.getFullYear() === now.getFullYear()) {
    return `${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`;
  }

  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())}`;
}

export function formatFullDateTime(isoString: string): string {
  const date = new Date(isoString);
  if (Number.isNaN(date.getTime())) return '';
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(
    date.getHours(),
  )}:${pad2(date.getMinutes())}`;
}

export function formatFileSize(bytes?: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

/**
 * 将备份计划的 UTC HH:mm 换算为本地时间展示；
 * 周计划（后端固定 UTC 周一执行）标明本地星期几，跨日时明确反映前一天或后一天。
 * @param timezoneOffsetMinutes 等同 Date#getTimezoneOffset()（UTC - 本地，分钟，如 UTC+8 为 -480）
 */
export function formatUtcScheduleToLocal(
  timeUtc: string,
  interval: 'daily' | 'weekly',
  timezoneOffsetMinutes: number = new Date().getTimezoneOffset(),
): string {
  const m = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(timeUtc.trim());
  if (!m) return '';
  const utcMins = Number(m[1]) * 60 + Number(m[2]);
  const localTotal = utcMins - timezoneOffsetMinutes;
  const dayDelta = Math.floor(localTotal / 1440);
  const localMins = ((localTotal % 1440) + 1440) % 1440;
  const hh = pad2(Math.floor(localMins / 60));
  const mm = pad2(localMins % 60);

  if (interval === 'weekly') {
    // 后端周计划固定在 UTC 周一（索引 1）执行
    const localWeekdayIdx = (((1 + dayDelta) % 7) + 7) % 7;
    const weekday = WEEKDAYS[localWeekdayIdx] ?? '周一';
    return `本地时间 ${weekday} ${hh}:${mm}`;
  }
  return `本地时间 ${hh}:${mm}`;
}
