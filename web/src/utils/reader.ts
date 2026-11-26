import type { Address } from '@/api/client';

export const FRAME_HEIGHT_MSG_TYPE = 'smail-frame-height';
export const FRAME_MIN_HEIGHT = 80;
export const FRAME_MAX_HEIGHT = 40000;

export interface OverflowElementMetric {
  overflow: string;
  overflowY: string;
  scrollHeight: number;
  clientHeight: number;
  rectTop: number;
}

export interface FrameMeasureSnapshot {
  docScrollHeight: number;
  bodyScrollHeight: number;
  bodyRectHeight: number;
  scrollY: number;
  elements: OverflowElementMetric[];
}

/**
 * 与 web/public/frame-helper.js 等价的纯函数高度计算：
 * 取 documentElement.scrollHeight、body.scrollHeight、body.getBoundingClientRect().height
 * 以及所有 overflow 非 visible 且 scrollHeight > clientHeight 元素的 rect.top + scrollY + scrollHeight 的最大值，
 * 并约束在 80~40000 之间。
 */
export function computeRobustFrameHeight(snapshot: FrameMeasureSnapshot): number {
  let maxH = Math.max(
    snapshot.docScrollHeight || 0,
    snapshot.bodyScrollHeight || 0,
    Math.ceil(snapshot.bodyRectHeight || 0),
  );

  const scrollY = snapshot.scrollY || 0;
  for (const el of snapshot.elements) {
    const isNonVisible =
      (el.overflow && el.overflow !== 'visible') || (el.overflowY && el.overflowY !== 'visible');
    if (isNonVisible && el.scrollHeight > el.clientHeight) {
      const bottom = el.rectTop + scrollY + el.scrollHeight;
      if (bottom > maxH) {
        maxH = bottom;
      }
    }
  }

  return Math.min(Math.max(Math.ceil(maxH), FRAME_MIN_HEIGHT), FRAME_MAX_HEIGHT);
}

/**
 * 反馈循环检测器：若连续 5 次上报高度均在增长，且每次增量与上一次高度之比保持近似固定比例
 * （典型如 100vh / 50vh 导致的反馈撑高），则锁定并停止继续增长。
 */
export function createHeightLoopGuard(maxConsecutive = 5, ratioTolerance = 0.05) {
  let lastHeight = 0;
  let consecutiveGrowth = 0;
  let lastRatio: number | null = null;
  let locked = false;

  return {
    accept(nextHeight: number): number | null {
      const clamped = Math.min(Math.max(Math.ceil(nextHeight), FRAME_MIN_HEIGHT), FRAME_MAX_HEIGHT);
      if (locked && clamped > lastHeight) {
        return null;
      }
      if (clamped === lastHeight) {
        return null;
      }
      if (lastHeight > 0 && clamped > lastHeight) {
        const ratio = (clamped - lastHeight) / lastHeight;
        if (lastRatio !== null && Math.abs(ratio - lastRatio) <= ratioTolerance) {
          consecutiveGrowth += 1;
        } else {
          consecutiveGrowth = 1;
        }
        lastRatio = ratio;
        if (consecutiveGrowth >= maxConsecutive) {
          locked = true;
          return null;
        }
      } else {
        consecutiveGrowth = 0;
        lastRatio = null;
        if (clamped < lastHeight) {
          locked = false;
        }
      }
      lastHeight = clamped;
      return clamped;
    },
    isLocked(): boolean {
      return locked;
    },
  };
}

/**
 * 简单 LRU 缓存（用于邮件详情缓存，默认上限 30 封）
 */
export function createLruCache<K, V>(maxSize = 30) {
  const map = new Map<K, V>();

  return {
    get(key: K): V | undefined {
      if (!map.has(key)) return undefined;
      const val = map.get(key) as V;
      map.delete(key);
      map.set(key, val);
      return val;
    },
    set(key: K, value: V): void {
      if (map.has(key)) {
        map.delete(key);
      } else if (map.size >= maxSize) {
        const oldest = map.keys().next().value;
        if (oldest !== undefined) {
          map.delete(oldest);
        }
      }
      map.set(key, value);
    },
    has(key: K): boolean {
      return map.has(key);
    },
    delete(key: K): void {
      map.delete(key);
    },
    keys(): K[] {
      return Array.from(map.keys());
    },
    clear(): void {
      map.clear();
    },
    size(): number {
      return map.size;
    },
  };
}

/**
 * 严格校验来自正文 iframe 的高度上报消息：
 * 必须匹配 event.source === iframe.contentWindow、type、id，并将高度约束在 80~40000。
 */
export function validateFrameHeightMessage(
  ev: { source: MessageEventSource | null; data: unknown },
  expectedSource: Window | null | undefined,
  expectedId: string,
): number | null {
  if (!expectedSource || ev.source !== expectedSource) return null;
  if (!ev.data || typeof ev.data !== 'object') return null;
  const payload = ev.data as Record<string, unknown>;
  if (payload.type !== FRAME_HEIGHT_MSG_TYPE) return null;
  if (payload.id !== expectedId) return null;
  if (typeof payload.height !== 'number' || !Number.isFinite(payload.height)) return null;
  const rounded = Math.ceil(payload.height);
  return Math.min(Math.max(rounded, FRAME_MIN_HEIGHT), FRAME_MAX_HEIGHT);
}

export interface PlainTextToken {
  type: 'text' | 'link';
  text: string;
  href?: string;
}

const SAFE_LINK_RE =
  /\b(https?:\/\/[A-Za-z0-9\-._~:/?#[\]@!$&'()*+,;=%]+|mailto:[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,})/gi;
const TRAILING_PUNCT_RE = /[.,;:!?)]+$/;

/**
 * 将单行纯文本拆分为普通文本与安全链接片段：
 * 仅允许 http://、https://、mailto:，绝不转换 javascript:、data: 等危险协议。
 */
export function tokenizePlainLine(line: string): PlainTextToken[] {
  if (!line) return [];
  const tokens: PlainTextToken[] = [];
  let lastIndex = 0;
  SAFE_LINK_RE.lastIndex = 0;

  let match: RegExpExecArray | null = SAFE_LINK_RE.exec(line);
  while (match !== null) {
    const start = match.index;
    let raw = match[0];
    // 剔除链接末尾紧跟的标点符号
    const punctMatch = raw.match(TRAILING_PUNCT_RE);
    if (punctMatch) {
      raw = raw.slice(0, raw.length - punctMatch[0].length);
    }

    if (start > lastIndex) {
      tokens.push({ type: 'text', text: line.slice(lastIndex, start) });
    }

    const lower = raw.toLowerCase();
    if (
      lower.startsWith('http://') ||
      lower.startsWith('https://') ||
      lower.startsWith('mailto:')
    ) {
      tokens.push({ type: 'link', text: raw, href: raw });
    } else {
      tokens.push({ type: 'text', text: raw });
    }

    lastIndex = start + raw.length;
    SAFE_LINK_RE.lastIndex = lastIndex;
    match = SAFE_LINK_RE.exec(line);
  }

  if (lastIndex < line.length) {
    tokens.push({ type: 'text', text: line.slice(lastIndex) });
  }
  return tokens;
}

export interface PlainTextBlock {
  type: 'body' | 'quote';
  lines: string[];
}

const QUOTE_DIVIDER_PATTERNS: RegExp[] = [
  /^\s*-{3,}\s*(原始邮件|Original Message)\s*-{3,}\s*$/i,
  /^\s*On\s+.+\s+wrote:\s*$/i,
  /^\s*在\s+.+写道[：:]\s*$/,
];

function isQuoteDivider(line: string): boolean {
  return QUOTE_DIVIDER_PATTERNS.some((re) => re.test(line));
}

function isChevronQuote(line: string): boolean {
  return /^\s*>/.test(line);
}

/**
 * 解析纯文本邮件正文，识别并折叠引用内容：
 * - 连续以 `>` 开头的引用行
 * - `-----原始邮件-----` / `-----Original Message-----` / `On ... wrote:` / `在 ... 写道:` 及其后全部内容
 */
export function parsePlainTextBlocks(text: string): PlainTextBlock[] {
  const normalized = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  const lines = normalized.split('\n');
  const blocks: PlainTextBlock[] = [];

  let i = 0;
  let bodyBuf: string[] = [];

  function flushBody(): void {
    if (bodyBuf.length > 0) {
      blocks.push({ type: 'body', lines: bodyBuf });
      bodyBuf = [];
    }
  }

  while (i < lines.length) {
    const line = lines[i] ?? '';
    if (isQuoteDivider(line)) {
      flushBody();
      blocks.push({ type: 'quote', lines: lines.slice(i) });
      break;
    }

    if (isChevronQuote(line)) {
      flushBody();
      const quoteBuf: string[] = [];
      while (i < lines.length && isChevronQuote(lines[i] ?? '')) {
        quoteBuf.push(lines[i] ?? '');
        i += 1;
      }
      blocks.push({ type: 'quote', lines: quoteBuf });
      continue;
    }

    bodyBuf.push(line);
    i += 1;
  }

  flushBody();
  return blocks;
}

export function isSameAddress(a?: string, b?: string): boolean {
  if (!a || !b) return false;
  return a.trim().toLowerCase() === b.trim().toLowerCase();
}

export function formatAddressDisplay(addr: Address, ownEmail?: string): string {
  if (ownEmail && isSameAddress(addr.address, ownEmail)) {
    return '我';
  }
  return addr.name || addr.address;
}

/**
 * 将收件人与抄送折叠为一行摘要，如「发给 我、另外 2 人」
 */
export function formatRecipientSummary(
  to: Address[] | undefined,
  cc: Address[] | undefined,
  ownEmail?: string,
): string {
  const all = [...(to ?? []), ...(cc ?? [])];
  if (all.length === 0) return '发给 未知收件人';

  // 若包含当前账户邮箱，优先将“我”排在首位
  const ownIdx = ownEmail ? all.findIndex((a) => isSameAddress(a.address, ownEmail)) : -1;
  const firstLabel = ownIdx >= 0 ? '我' : formatAddressDisplay(all[0]!, ownEmail);

  const restCount = all.length - 1;
  if (restCount <= 0) {
    return `发给 ${firstLabel}`;
  }
  return `发给 ${firstLabel}、另外 ${restCount} 人`;
}

export type AttachmentKind = 'pdf' | 'image' | 'doc' | 'sheet' | 'archive' | 'other';

export interface AttachmentKindMeta {
  kind: AttachmentKind;
  label: string;
}

/**
 * 附件文件类型映射：pdf / 图片 / 文档 / 表格 / 压缩包 / 其他
 */
export function getAttachmentKind(filename?: string, contentType?: string): AttachmentKindMeta {
  const ct = (contentType ?? '').toLowerCase();
  const name = (filename ?? '').toLowerCase();
  const ext = name.includes('.') ? name.slice(name.lastIndexOf('.') + 1) : '';

  if (ct === 'application/pdf' || ext === 'pdf') {
    return { kind: 'pdf', label: 'PDF' };
  }
  if (
    ct.startsWith('image/') ||
    ['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg', 'bmp', 'avif', 'heic'].includes(ext)
  ) {
    return { kind: 'image', label: '图片' };
  }
  if (
    ct.includes('spreadsheet') ||
    ct.includes('excel') ||
    ct === 'text/csv' ||
    ['xls', 'xlsx', 'csv', 'ods', 'numbers'].includes(ext)
  ) {
    return { kind: 'sheet', label: '表格' };
  }
  if (
    ct.includes('wordprocessingml') ||
    ct.includes('msword') ||
    ct === 'application/rtf' ||
    ['doc', 'docx', 'odt', 'rtf', 'txt', 'md', 'pages'].includes(ext)
  ) {
    return { kind: 'doc', label: '文档' };
  }
  if (
    ct.includes('zip') ||
    ct.includes('tar') ||
    ct.includes('gzip') ||
    ct.includes('x-rar') ||
    ct.includes('7z') ||
    ['zip', 'tar', 'gz', 'tgz', 'rar', '7z', 'bz2', 'xz'].includes(ext)
  ) {
    return { kind: 'archive', label: '压缩包' };
  }
  return { kind: 'other', label: '文件' };
}
