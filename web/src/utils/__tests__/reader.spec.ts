import { describe, expect, it, vi } from 'vitest';
import {
  applySmartDarkToDocument,
  computeRobustFrameHeight,
  createLruCache,
  formatRecipientSummary,
  getAttachmentKind,
  measureFrameDocumentHeight,
  parsePlainTextBlocks,
  setupQuoteFoldingInDocument,
  tokenizePlainLine,
} from '@/utils/reader';

describe('阅读页工具函数', () => {
  describe('纯文本链接自动识别', () => {
    it('转换 http/https/mailto 链接并剥离末尾标点', () => {
      const tokens = tokenizePlainLine(
        '访问 https://example.com/docs，或联系 mailto:hi@smail.test.',
      );
      expect(tokens).toEqual([
        { type: 'text', text: '访问 ' },
        { type: 'link', text: 'https://example.com/docs', href: 'https://example.com/docs' },
        { type: 'text', text: '，或联系 ' },
        { type: 'link', text: 'mailto:hi@smail.test', href: 'mailto:hi@smail.test' },
        { type: 'text', text: '.' },
      ]);
    });

    it('绝不转换 javascript: 与 data: 协议', () => {
      const tokens = tokenizePlainLine(
        '点击 javascript:alert(1) 或 data:text/html,<script>alert(1)</script>',
      );
      expect(tokens.every((t) => t.type === 'text')).toBe(true);
    });
  });

  describe('纯文本引用折叠', () => {
    it('折叠以 > 开头的连续引用行', () => {
      const blocks = parsePlainTextBlocks('收到，谢谢！\n\n> 上一封内容第一行\n> 上一封内容第二行');
      expect(blocks).toEqual([
        { type: 'body', lines: ['收到，谢谢！', ''] },
        { type: 'quote', lines: ['> 上一封内容第一行', '> 上一封内容第二行'] },
      ]);
    });

    it('折叠 -----原始邮件----- 与 On ... wrote: 之后的全部内容', () => {
      const cn = parsePlainTextBlocks('好的。\n-----原始邮件-----\n发件人: Alice\n正文');
      expect(cn.map((b) => b.type)).toEqual(['body', 'quote']);
      expect(cn[1]?.lines[0]).toBe('-----原始邮件-----');

      const en = parsePlainTextBlocks('LGTM!\nOn Tue, Nov 25, 2026 at 10:00 AM Bob wrote:\nHi all');
      expect(en.map((b) => b.type)).toEqual(['body', 'quote']);
      expect(en[1]?.lines[0]).toContain('wrote:');
    });
  });

  describe('收件人折叠与“我”的识别', () => {
    it('将当前账户识别为“我”并统计其余人数', () => {
      expect(
        formatRecipientSummary(
          [{ name: 'Alice', address: 'alice@test.local' }],
          undefined,
          'ALICE@test.local',
        ),
      ).toBe('发给 我');

      expect(
        formatRecipientSummary(
          [
            { name: 'Bob', address: 'bob@test.local' },
            { name: 'Alice', address: 'alice@test.local' },
          ],
          [{ name: 'Carol', address: 'carol@test.local' }],
          'alice@test.local',
        ),
      ).toBe('发给 我、另外 2 人');

      expect(
        formatRecipientSummary(
          [
            { name: 'Bob', address: 'bob@test.local' },
            { name: 'Carol', address: 'carol@test.local' },
          ],
          undefined,
          'alice@test.local',
        ),
      ).toBe('发给 Bob、另外 1 人');
    });
  });

  describe('附件类型图标映射', () => {
    it('正确映射 pdf、图片、文档、表格、压缩包与其他', () => {
      expect(getAttachmentKind('report.pdf', 'application/pdf').kind).toBe('pdf');
      expect(getAttachmentKind('photo.png', 'image/png').kind).toBe('image');
      expect(
        getAttachmentKind(
          'spec.docx',
          'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        ).kind,
      ).toBe('doc');
      expect(getAttachmentKind('budget.xlsx', 'application/vnd.ms-excel').kind).toBe('sheet');
      expect(getAttachmentKind('logs.tar.gz', 'application/gzip').kind).toBe('archive');
      expect(getAttachmentKind('unknown.bin', 'application/octet-stream').kind).toBe('other');
    });
  });

  describe('父页面高度测量、智能暗色、HTML 引用折叠与 LRU 缓存（T-39）', () => {
    it('存在 height:100%+overflow:hidden 裁切容器时取其 rect.top + scrollY + scrollHeight', () => {
      const h = computeRobustFrameHeight({
        docScrollHeight: 160,
        bodyScrollHeight: 160,
        bodyRectHeight: 160,
        scrollY: 0,
        elements: [
          {
            overflow: 'hidden',
            overflowY: 'hidden',
            clientHeight: 160,
            scrollHeight: 2040,
            rectTop: 12,
          },
          {
            overflow: 'visible',
            overflowY: 'visible',
            clientHeight: 100,
            scrollHeight: 5000,
            rectTop: 0,
          },
        ],
      });
      expect(h).toBe(2052);
    });

    it('measureFrameDocumentHeight 对短邮件使用下限 120 + 8 = 128', () => {
      const doc = document.implementation.createHTMLDocument('short');
      doc.body.innerHTML = '<p>hi</p>';
      Object.defineProperty(doc.body, 'scrollHeight', { configurable: true, value: 40 });
      Object.defineProperty(doc.documentElement, 'scrollHeight', { configurable: true, value: 40 });
      expect(measureFrameDocumentHeight(doc)).toBe(128);
    });

    it('applySmartDarkToDocument 转换白底黑字并保留品牌色块与图片', () => {
      const doc = document.implementation.createHTMLDocument('dark');
      doc.body.innerHTML = `
        <div id="card" style="background-color: rgb(255, 255, 255); color: rgb(17, 24, 39);">正文</div>
        <a id="cta" style="background-color: rgb(37, 99, 235); color: rgb(255, 255, 255);">按钮</a>
        <img id="pic" src="data:image/gif;base64,R0lGODlhAQABAAAAACw=" />
      `;
      applySmartDarkToDocument(doc);

      expect(doc.documentElement.style.colorScheme).toBe('dark');
      const card = doc.getElementById('card') as HTMLElement;
      const cta = doc.getElementById('cta') as HTMLElement;
      expect(card.style.backgroundColor).toBe('rgb(21, 26, 35)');
      expect(card.style.color).toBe('rgb(226, 232, 240)');
      expect(cta.getAttribute('data-smail-brand')).toBe('1');
      expect(cta.style.backgroundColor).toBe('rgb(37, 99, 235)');
    });

    it('setupQuoteFoldingInDocument 折叠 .gmail_quote 与 #divRplyFwdMsg，点击展开并触发回调', () => {
      const doc = document.implementation.createHTMLDocument('quote');
      doc.body.innerHTML = `
        <p>主回复内容</p>
        <div class="gmail_quote">上一封引用内容</div>
      `;
      const onToggle = vi.fn();
      setupQuoteFoldingInDocument(doc, onToggle);

      const toggleBtn = doc.querySelector('.smail-quote-toggle') as HTMLButtonElement | null;
      const quoteBody = doc.querySelector('.smail-quote-body') as HTMLElement | null;
      expect(toggleBtn).not.toBeNull();
      expect(quoteBody).not.toBeNull();
      expect(toggleBtn?.getAttribute('aria-expanded')).toBe('false');
      expect(quoteBody?.style.display).toBe('none');

      toggleBtn?.click();
      expect(toggleBtn?.getAttribute('aria-expanded')).toBe('true');
      expect(quoteBody?.style.display).toBe('block');
      expect(onToggle).toHaveBeenCalledTimes(1);
    });

    it('LRU 缓存超过上限时淘汰最久未访问条目', () => {
      const cache = createLruCache<string, number>(3);
      cache.set('a', 1);
      cache.set('b', 2);
      cache.set('c', 3);
      expect(cache.get('a')).toBe(1);
      cache.set('d', 4);
      expect(cache.has('b')).toBe(false);
      expect(cache.has('a')).toBe(true);
      expect(cache.has('c')).toBe(true);
      expect(cache.has('d')).toBe(true);
      expect(cache.size()).toBe(3);
    });
  });
});
