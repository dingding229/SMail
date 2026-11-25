import type { Attachment } from '@/api/client';

/**
 * 生成符合 ^[A-Za-z0-9._@-]{1,128}$ 的内联图片 Content-ID
 */
export function generateContentId(prefix = 'img'): string {
  const safePrefix = prefix.replace(/[^A-Za-z0-9._-]/g, '').slice(0, 16) || 'img';
  const rand = Math.random().toString(36).slice(2, 10);
  return `${safePrefix}-${Date.now()}-${rand}@smail.inline`;
}

/**
 * 发送或保存草稿前，将编辑器正文中的预览 URL（blob: 或草稿签名 URL）还原为 cid:<contentId>
 */
export function replaceUrlsWithCid(html: string, urlToCid: Map<string, string>): string {
  if (!html || urlToCid.size === 0) return html;
  return html.replace(/<img\b[^>]*>/gi, (tag) => {
    const srcMatch = tag.match(/\bsrc=(["'])([^"']+)\1/i);
    if (!srcMatch) return tag;
    const rawSrc = srcMatch[2] ?? '';
    const decodedSrc = rawSrc.replace(/&amp;/g, '&');
    const cid = urlToCid.get(rawSrc) ?? urlToCid.get(decodedSrc);
    if (!cid) return tag;
    return tag.replace(srcMatch[0], `src="cid:${cid}"`);
  });
}

/**
 * 从草稿 HTML 与附件列表中提取「签名 URL -> contentId」映射，
 * 以便重新保存或发送草稿时把后端改写后的签名 URL 还原回 cid:<contentId>
 */
export function extractDraftInlineImageMap(
  html: string,
  attachments: Attachment[],
): Map<string, string> {
  const map = new Map<string, string>();
  if (!html || attachments.length === 0) return map;

  const inlineAtts = attachments.filter((a) => Boolean(a.id) && Boolean(a.contentId));
  if (inlineAtts.length === 0) return map;

  const imgRegex = /<img\b[^>]*\bsrc=(["'])([^"']+)\1[^>]*>/gi;
  let match: RegExpExecArray | null;
  while ((match = imgRegex.exec(html)) !== null) {
    const rawSrc = match[2] ?? '';
    const decodedSrc = rawSrc.replace(/&amp;/g, '&');
    for (const att of inlineAtts) {
      if (!att.id || !att.contentId) continue;
      const needle = `/attachments/${encodeURIComponent(att.id)}`;
      const rawNeedle = `/attachments/${att.id}`;
      if (decodedSrc.includes(needle) || decodedSrc.includes(rawNeedle)) {
        map.set(decodedSrc, att.contentId);
        map.set(rawSrc, att.contentId);
      }
    }
  }
  return map;
}

/**
 * 提取正文中实际仍然被引用的 cid 集合（避免发送已被用户删掉的内联图片）
 */
export function extractReferencedCids(html: string): Set<string> {
  const result = new Set<string>();
  if (!html) return result;
  const regex = /\bsrc=(["'])cid:([^"']+)\1/gi;
  let match: RegExpExecArray | null;
  while ((match = regex.exec(html)) !== null) {
    if (match[2]) result.add(match[2]);
  }
  return result;
}
