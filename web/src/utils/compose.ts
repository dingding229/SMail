import type { Address, MessageDetail } from '@/api/client';
import { formatFullDateTime } from './date';

const EMAIL_RE = /^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/;

export function isValidEmail(email: string): boolean {
  return EMAIL_RE.test(email.trim());
}

/**
 * 解析单个或多个粘贴的邮件地址（支持 "显示名 <a@b.com>"、逗号/分号/换行分隔）
 */
export function parseAddressInput(raw: string): { valid: Address[]; invalid: string[] } {
  const valid: Address[] = [];
  const invalid: string[] = [];

  const tokens = raw
    .split(/[,;\n\r]+/)
    .map((s) => s.trim())
    .filter(Boolean);

  for (const token of tokens) {
    const angleMatch = token.match(/^(?:"?([^"<>]*)"?\s*)?<([^<>\s]+)>$/);
    if (angleMatch) {
      const name = (angleMatch[1] ?? '').trim();
      const address = (angleMatch[2] ?? '').trim();
      if (isValidEmail(address)) {
        valid.push(name ? { name, address } : { address });
      } else {
        invalid.push(token);
      }
      continue;
    }

    if (isValidEmail(token)) {
      valid.push({ address: token });
    } else {
      invalid.push(token);
    }
  }

  return { valid, invalid };
}

export function dedupeAddresses(list: Address[], excludeEmails: string[] = []): Address[] {
  const excluded = new Set(excludeEmails.map((e) => e.trim().toLowerCase()));
  const seen = new Set<string>();
  const result: Address[] = [];

  for (const item of list) {
    const key = item.address.trim().toLowerCase();
    if (!key || excluded.has(key) || seen.has(key)) continue;
    seen.add(key);
    result.push(
      item.name
        ? { name: item.name, address: item.address.trim() }
        : { address: item.address.trim() },
    );
  }
  return result;
}

/**
 * 计算回复 / 全部回复 / 转发的初始收件人与抄送人
 */
export function computeReplyRecipients(
  detail: Pick<MessageDetail, 'from' | 'to' | 'cc' | 'replyTo'>,
  mode: 'reply' | 'replyAll' | 'forward',
  ownEmails: string[],
): { to: Address[]; cc: Address[] } {
  if (mode === 'forward') {
    return { to: [], cc: [] };
  }

  const primaryReplyTo =
    detail.replyTo && detail.replyTo.length > 0 ? detail.replyTo : [detail.from];

  if (mode === 'reply') {
    return { to: dedupeAddresses(primaryReplyTo), cc: [] };
  }

  // replyAll：去掉自己所有账户地址；若去掉后 to 为空则保留原发件人
  let to = dedupeAddresses(primaryReplyTo, ownEmails);
  if (to.length === 0) {
    to = dedupeAddresses(primaryReplyTo);
  }
  const toKeys = to.map((a) => a.address);
  const ccPool = [...(detail.to ?? []), ...(detail.cc ?? [])];
  const cc = dedupeAddresses(ccPool, [...ownEmails, ...toKeys]);

  return { to, cc };
}

/**
 * 生成回复 / 转发主题前缀，避免重复叠加
 */
export function formatSubjectPrefix(
  subject: string,
  mode: 'new' | 'reply' | 'replyAll' | 'forward',
): string {
  const trimmed = subject.trim();
  if (mode === 'new') return trimmed;
  if (mode === 'forward') {
    if (/^(fwd?|转发)\s*[:：]/i.test(trimmed)) return trimmed;
    return trimmed ? `Fwd: ${trimmed}` : 'Fwd: ';
  }
  if (/^(re|回复)\s*[:：]/i.test(trimmed)) return trimmed;
  return trimmed ? `Re: ${trimmed}` : 'Re: ';
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

/**
 * 清洗粘贴的外部 HTML（移除 script、style、link、iframe、on* 事件与 javascript: 协议）
 */
export function sanitizePastedHtml(rawHtml: string): string {
  if (typeof DOMParser === 'undefined') {
    return escapeHtml(rawHtml);
  }
  const doc = new DOMParser().parseFromString(rawHtml, 'text/html');
  const blockedTags = 'script,style,link,iframe,object,embed,meta,base,form,input,button,svg';
  doc.body.querySelectorAll(blockedTags).forEach((el) => el.remove());

  const allowedTags = new Set([
    'P',
    'BR',
    'DIV',
    'SPAN',
    'B',
    'STRONG',
    'I',
    'EM',
    'U',
    'UL',
    'OL',
    'LI',
    'BLOCKQUOTE',
    'A',
    'CODE',
    'PRE',
  ]);

  const walk = (node: Element) => {
    const children = Array.from(node.children);
    for (const child of children) {
      walk(child);
      if (!allowedTags.has(child.tagName)) {
        const frag = doc.createDocumentFragment();
        while (child.firstChild) frag.appendChild(child.firstChild);
        child.replaceWith(frag);
        continue;
      }
      for (const attr of Array.from(child.attributes)) {
        const name = attr.name.toLowerCase();
        const value = attr.value.trim();
        if (name.startsWith('on') || name === 'style' || name === 'class' || name === 'id') {
          child.removeAttribute(attr.name);
        } else if (name === 'href') {
          if (!/^https?:\/\/|^mailto:/i.test(value)) {
            child.removeAttribute(attr.name);
          } else {
            child.setAttribute('rel', 'noopener noreferrer');
            child.setAttribute('target', '_blank');
          }
        } else if (name !== 'rel' && name !== 'target') {
          child.removeAttribute(attr.name);
        }
      }
    }
  };

  walk(doc.body);
  return doc.body.innerHTML;
}

/**
 * 构建回复 / 转发引用块
 */
export function buildQuotedHtml(
  detail: Pick<MessageDetail, 'date' | 'from' | 'html' | 'text'>,
): string {
  const timeStr = formatFullDateTime(detail.date);
  const sender = escapeHtml(
    detail.from.name ? `${detail.from.name} <${detail.from.address}>` : detail.from.address,
  );
  const inner = detail.html
    ? sanitizePastedHtml(detail.html)
    : `<p>${escapeHtml(detail.text ?? '').replace(/\n/g, '<br>')}</p>`;

  return `<p><br></p><p>在 ${timeStr}，${sender} 写道：</p><blockquote style="border-left:3px solid #cbd5e1;margin:8px 0;padding:4px 12px;color:#4b5563">${inner}</blockquote>`;
}

/**
 * 插入或替换账户签名
 */
export function replaceAccountSignature(html: string, signature?: string): string {
  const cleaned = html.replace(/<div data-smail-sig="1">[\s\S]*?<\/div>/gi, '').trimEnd();
  const sig = signature?.trim();
  if (!sig) return cleaned;
  return `${cleaned}<div data-smail-sig="1"><p><br></p><p>--</p>${sig}</div>`;
}

/**
 * 检测主题或正文是否提及“附件”
 */
export function mentionsAttachment(subject: string, html: string): boolean {
  const plain = `${subject} ${html.replace(/<[^>]+>/g, ' ')}`;
  return /附件|attachment|attached/i.test(plain);
}

/**
 * 自动保存草稿控制器：停止编辑 3s 后防抖保存，首次 POST、之后 PUT 并更新 draftId
 */
export function createDraftAutoSaver(
  handlers: {
    postDraft: () => Promise<string>;
    putDraft: (draftId: string) => Promise<string>;
    onSaved?: (draftId: string) => void;
    onError?: (err: unknown) => void;
  },
  delayMs = 3000,
) {
  let draftId: string | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let inFlight = false;

  function setDraftId(id: string | null): void {
    draftId = id;
  }

  function getDraftId(): string | null {
    return draftId;
  }

  function cancel(): void {
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  }

  async function saveNow(): Promise<string | null> {
    cancel();
    if (inFlight) return draftId;
    inFlight = true;
    try {
      const nextId = draftId ? await handlers.putDraft(draftId) : await handlers.postDraft();
      draftId = nextId;
      handlers.onSaved?.(nextId);
      return nextId;
    } catch (err) {
      handlers.onError?.(err);
      return null;
    } finally {
      inFlight = false;
    }
  }

  function schedule(): void {
    cancel();
    timer = setTimeout(() => {
      timer = null;
      void saveNow();
    }, delayMs);
  }

  return { setDraftId, getDraftId, schedule, saveNow, cancel };
}

/**
 * 延迟发送（撤销发送）：延迟 delayMs（默认 5 秒）后再真正调用 /send，期间可取消
 */
export function createUndoableSend(delayMs = 5000) {
  let timer: ReturnType<typeof setTimeout> | null = null;

  function schedule(sendFn: () => Promise<void> | void): { cancel: () => boolean } {
    if (timer !== null) {
      clearTimeout(timer);
    }
    let pending = true;
    timer = setTimeout(() => {
      pending = false;
      timer = null;
      void sendFn();
    }, delayMs);

    return {
      cancel: () => {
        if (!pending || timer === null) return false;
        clearTimeout(timer);
        timer = null;
        pending = false;
        return true;
      },
    };
  }

  function clear(): void {
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  }

  return { schedule, clear };
}
