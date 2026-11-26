import type { Address } from '@/api/client';

export const FRAME_MIN_HEIGHT = 120;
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
 * 鲁棒高度计算纯函数：
 * 取 documentElement.scrollHeight、body.scrollHeight、body.getBoundingClientRect().height
 * 以及所有 overflow 非 visible 且 scrollHeight > clientHeight 元素的 rect.top + scrollY + scrollHeight 的最大值，
 * 并约束在 120~40000 之间。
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
 * 由父页面直接测量同源无脚本 iframe 的 contentDocument 高度：
 * 取 body.scrollHeight、documentElement.scrollHeight、body rect 与溢出裁切容器的最大值，
 * 下限 120，再加 8px 安全缓冲，上限 40000。
 */
export function measureFrameDocumentHeight(doc: Document): number {
  const root = doc.documentElement;
  const body = doc.body;
  if (!body) return FRAME_MIN_HEIGHT + 8;

  const view = doc.defaultView ?? (typeof window !== 'undefined' ? window : null);
  const scrollY = view?.scrollY || root?.scrollTop || 0;
  const elements: OverflowElementMetric[] = [];

  if (view && typeof view.getComputedStyle === 'function') {
    const nodes = body.querySelectorAll('*');
    for (let i = 0; i < nodes.length; i += 1) {
      const el = nodes[i] as HTMLElement | undefined;
      if (!el || el.scrollHeight <= el.clientHeight) continue;
      const cs = view.getComputedStyle(el);
      if (!cs) continue;
      const ov = cs.overflow || '';
      const ovY = cs.overflowY || '';
      if ((ov && ov !== 'visible') || (ovY && ovY !== 'visible')) {
        const rect = el.getBoundingClientRect();
        elements.push({
          overflow: ov,
          overflowY: ovY,
          scrollHeight: el.scrollHeight,
          clientHeight: el.clientHeight,
          rectTop: rect.top,
        });
      }
    }
  }

  const raw = computeRobustFrameHeight({
    docScrollHeight: root?.scrollHeight ?? 0,
    bodyScrollHeight: body.scrollHeight ?? 0,
    bodyRectHeight: body.getBoundingClientRect?.().height ?? 0,
    scrollY,
    elements,
  });

  return Math.min(Math.max(FRAME_MIN_HEIGHT, raw) + 8, FRAME_MAX_HEIGHT);
}

interface RgbaColor {
  r: number;
  g: number;
  b: number;
  a: number;
}

function parseRgba(str: string | null | undefined): RgbaColor | null {
  if (!str || str === 'transparent') return null;
  const m = str.match(/rgba?\(\s*([\d.]+)\s*,\s*([\d.]+)\s*,\s*([\d.]+)(?:\s*,\s*([\d.]+))?\s*\)/i);
  if (!m) return null;
  const r = Number(m[1]);
  const g = Number(m[2]);
  const b = Number(m[3]);
  const a = m[4] !== undefined ? Number(m[4]) : 1;
  if (!Number.isFinite(r) || !Number.isFinite(g) || !Number.isFinite(b) || !Number.isFinite(a)) {
    return null;
  }
  return { r, g, b, a };
}

function colorMetrics(c: RgbaColor): { lum: number; sat: number } {
  const lum = (0.299 * c.r + 0.587 * c.g + 0.114 * c.b) / 255;
  const max = Math.max(c.r, c.g, c.b) / 255;
  const min = Math.min(c.r, c.g, c.b) / 255;
  const sat = max === 0 ? 0 : (max - min) / max;
  return { lum, sat };
}

const DARK_SKIP_TAGS = new Set([
  'IMG',
  'SVG',
  'PICTURE',
  'VIDEO',
  'CANVAS',
  'IFRAME',
  'SCRIPT',
  'STYLE',
]);

const DARK_CARD_TAGS = new Set(['TABLE', 'TD', 'TH', 'PRE', 'BLOCKQUOTE']);

/**
 * 父页面直接作用于 iframe contentDocument 的智能暗色转换：
 * - 浅色背景（亮度 > 0.6）替换为暗色表面；
 * - 深色文字（亮度 < 0.4）替换为浅色文字；
 * - 中等亮度高饱和度品牌色块（按钮/头图）与图片/背景图/SVG 保持不变；
 * - 设置 color-scheme: dark。
 */
export function applySmartDarkToDocument(doc: Document): void {
  const root = doc.documentElement;
  const body = doc.body;
  if (!root || !body) return;

  root.style.colorScheme = 'dark';
  root.style.setProperty('background-color', '#151A23', 'important');
  body.style.setProperty('background-color', '#151A23', 'important');
  body.style.setProperty('color', '#E2E8F0', 'important');

  const view = doc.defaultView ?? (typeof window !== 'undefined' ? window : null);
  if (!view || typeof view.getComputedStyle !== 'function') return;

  const nodes = body.querySelectorAll('*');
  for (let i = 0; i < nodes.length; i += 1) {
    const el = nodes[i] as HTMLElement | undefined;
    if (!el || DARK_SKIP_TAGS.has(el.tagName) || el.closest?.('svg')) continue;

    const cs = view.getComputedStyle(el);
    if (!cs) continue;

    const hasBgImg = cs.backgroundImage && cs.backgroundImage !== 'none';
    if (hasBgImg) continue;

    const bg = parseRgba(cs.backgroundColor);
    let isBrandBlock = false;
    if (bg && bg.a > 0.05) {
      const bgm = colorMetrics(bg);
      if (bgm.sat >= 0.35 && bgm.lum >= 0.18 && bgm.lum <= 0.72) {
        isBrandBlock = true;
        el.setAttribute('data-smail-brand', '1');
      } else if (bgm.lum > 0.6) {
        const targetBg = DARK_CARD_TAGS.has(el.tagName) ? '#1C2330' : '#151A23';
        el.style.setProperty('background-color', targetBg, 'important');
      }
    }

    const insideBrand = isBrandBlock || Boolean(el.closest?.('[data-smail-brand="1"]'));
    if (!insideBrand) {
      const fg = parseRgba(cs.color);
      if (fg && fg.a > 0.05) {
        const fgm = colorMetrics(fg);
        if (fgm.lum < 0.4) {
          el.style.setProperty('color', el.tagName === 'A' ? '#60A5FA' : '#E2E8F0', 'important');
        }
      }
    }

    const border = parseRgba(cs.borderTopColor);
    if (border && border.a > 0.05) {
      const bm = colorMetrics(border);
      if (bm.lum > 0.6 && bm.sat < 0.3) {
        el.style.setProperty('border-color', '#2A3345', 'important');
      }
    }
  }
}

/**
 * 父页面直接作用于 iframe contentDocument 的 HTML 引用折叠：
 * 识别 .gmail_quote、blockquote[type="cite"]、#divRplyFwdMsg 及其后兄弟节点，
 * 折叠为“…”按钮并通过父页面绑定 onclick（iframe 内无任何脚本），展开后触发回调重测高度。
 */
export function setupQuoteFoldingInDocument(doc: Document, onToggle?: () => void): void {
  const body = doc.body;
  if (!body) return;

  const candidates = body.querySelectorAll('.gmail_quote, blockquote[type="cite"], #divRplyFwdMsg');
  for (let i = 0; i < candidates.length; i += 1) {
    const target = candidates[i] as HTMLElement | undefined;
    if (!target || !target.parentNode) continue;
    if (target.closest?.('.smail-quote-body')) continue;

    const wrap = doc.createElement('div');
    wrap.className = 'smail-quote-wrap';

    const btn = doc.createElement('button');
    btn.type = 'button';
    btn.className = 'smail-quote-toggle';
    btn.textContent = '…';
    btn.setAttribute('aria-expanded', 'false');
    btn.setAttribute('aria-label', '展开或收起引用内容');

    const quoteBody = doc.createElement('div');
    quoteBody.className = 'smail-quote-body';
    quoteBody.style.display = 'none';

    const parent = target.parentNode;
    parent.insertBefore(wrap, target);

    if (target.id === 'divRplyFwdMsg') {
      let curr: ChildNode | null = target;
      while (curr) {
        const next: ChildNode | null = curr.nextSibling;
        quoteBody.appendChild(curr);
        curr = next;
      }
    } else {
      quoteBody.appendChild(target);
    }

    wrap.appendChild(btn);
    wrap.appendChild(quoteBody);

    btn.onclick = () => {
      const expanded = btn.getAttribute('aria-expanded') === 'true';
      btn.setAttribute('aria-expanded', expanded ? 'false' : 'true');
      quoteBody.style.display = expanded ? 'none' : 'block';
      onToggle?.();
    };
  }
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
