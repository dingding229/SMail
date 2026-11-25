import { describe, expect, it } from 'vitest';
import type { Attachment } from '@/api/client';
import {
  extractDraftInlineImageMap,
  extractReferencedCids,
  generateContentId,
  replaceUrlsWithCid,
} from '@/utils/inlineImages';

describe('内联图片 cid 与预览/签名 URL 互相转换', () => {
  it('生成符合契约正则的 Content-ID', () => {
    const cid = generateContentId('截图 01!');
    expect(cid).toMatch(/^[A-Za-z0-9._@-]{1,128}$/);
  });

  it('将编辑器中的 blob 预览 URL 还原为 cid: 引用并提取活跃 cid', () => {
    const html =
      '<p>看图：</p><img src="blob:http://localhost:8080/abc-123" alt="图1" /><img src="https://example.com/ext.png" />';
    const map = new Map<string, string>([
      ['blob:http://localhost:8080/abc-123', 'img-1@smail.inline'],
    ]);
    const outgoing = replaceUrlsWithCid(html, map);
    expect(outgoing).toContain('src="cid:img-1@smail.inline"');
    expect(outgoing).toContain('src="https://example.com/ext.png"');

    const cids = extractReferencedCids(outgoing);
    expect(Array.from(cids)).toEqual(['img-1@smail.inline']);
  });

  it('重新打开草稿时，将后端改写的签名附件 URL 还原回原始 cid', () => {
    const signedUrl = '/api/v1/messages/draft-1/attachments/att-9?exp=1700000000&sig=abcdef';
    const draftHtml = `<p>草稿正文</p><img src="${signedUrl.replace(/&/g, '&amp;')}" alt="inline" />`;
    const attachments: Attachment[] = [
      {
        id: 'att-9',
        filename: 'photo.png',
        contentType: 'image/png',
        size: 1024,
        inline: true,
        contentId: 'photo-9@smail.inline',
      },
      {
        id: 'att-10',
        filename: 'doc.pdf',
        contentType: 'application/pdf',
        size: 2048,
        inline: false,
        contentId: null,
      },
    ];

    const urlToCid = extractDraftInlineImageMap(draftHtml, attachments);
    expect(urlToCid.get(signedUrl)).toBe('photo-9@smail.inline');

    const restored = replaceUrlsWithCid(draftHtml, urlToCid);
    expect(restored).toContain('src="cid:photo-9@smail.inline"');
  });
});
