export interface AvatarTone {
  bg: string;
  fg: string;
}

// 柔和且对比度清晰的发件人头像色板（未读态使用）
const UNREAD_PALETTE: AvatarTone[] = [
  { bg: '#dbeafe', fg: '#1d4ed8' }, // cobalt
  { bg: '#d1fae5', fg: '#047857' }, // emerald
  { bg: '#ffedd5', fg: '#c2410c' }, // coral
  { bg: '#ede9fe', fg: '#6d28d9' }, // violet
  { bg: '#ffe4e6', fg: '#be123c' }, // rose
  { bg: '#ccfbf1', fg: '#0f766e' }, // teal
  { bg: '#fef3c7', fg: '#b45309' }, // amber
  { bg: '#e0e7ff', fg: '#4338ca' }, // indigo
];

/**
 * 提取发件人首字：中文取第一个汉字，英文取首字母大写；无显示名则取邮箱前缀首字符
 */
export function getSenderInitial(from: { name?: string; address: string }): string {
  const raw = (from.name || from.address || '?').trim();
  if (!raw) return '?';
  const cleaned = raw.replace(/^["'<\s]+/, '');
  const first = Array.from(cleaned)[0] ?? '?';
  return /[a-z]/.test(first) ? first.toUpperCase() : first;
}

/**
 * 基于发件人邮箱地址的确定性哈希
 */
export function hashAddress(address: string): number {
  const normalized = address.trim().toLowerCase();
  let h = 2166136261;
  for (let i = 0; i < normalized.length; i += 1) {
    h ^= normalized.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return h >>> 0;
}

export function getSenderAvatarTone(address: string, seen: boolean): AvatarTone {
  if (seen) {
    return { bg: 'var(--color-bg-hover)', fg: 'var(--color-text-secondary)' };
  }
  const idx = hashAddress(address) % UNREAD_PALETTE.length;
  return UNREAD_PALETTE[idx] ?? UNREAD_PALETTE[0]!;
}
