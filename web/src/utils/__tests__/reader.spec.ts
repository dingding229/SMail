import { describe, expect, it } from 'vitest';
import {
  computeRobustFrameHeight,
  createHeightLoopGuard,
  createLruCache,
  formatRecipientSummary,
  FRAME_HEIGHT_MSG_TYPE,
  FRAME_MAX_HEIGHT,
  FRAME_MIN_HEIGHT,
  getAttachmentKind,
  parsePlainTextBlocks,
  tokenizePlainLine,
  validateFrameHeightMessage,
} from '@/utils/reader';

describe('阅读页 v2 工具函数', () => {
  describe('高度消息来源与边界校验', () => {
    const fakeWin = {} as Window;
    const otherWin = {} as Window;

    it('拒绝伪造的 source、type、id 与非法高度', () => {
      expect(
        validateFrameHeightMessage(
          { source: otherWin, data: { type: FRAME_HEIGHT_MSG_TYPE, id: 'f1', height: 500 } },
          fakeWin,
          'f1',
        ),
      ).toBeNull();

      expect(
        validateFrameHeightMessage(
          { source: fakeWin, data: { type: 'other-type', id: 'f1', height: 500 } },
          fakeWin,
          'f1',
        ),
      ).toBeNull();

      expect(
        validateFrameHeightMessage(
          { source: fakeWin, data: { type: FRAME_HEIGHT_MSG_TYPE, id: 'wrong', height: 500 } },
          fakeWin,
          'f1',
        ),
      ).toBeNull();

      expect(
        validateFrameHeightMessage(
          { source: fakeWin, data: { type: FRAME_HEIGHT_MSG_TYPE, id: 'f1', height: Number.NaN } },
          fakeWin,
          'f1',
        ),
      ).toBeNull();
    });

    it('合法消息返回高度并约束在 80~40000', () => {
      expect(
        validateFrameHeightMessage(
          { source: fakeWin, data: { type: FRAME_HEIGHT_MSG_TYPE, id: 'f1', height: 642.3 } },
          fakeWin,
          'f1',
        ),
      ).toBe(643);

      expect(
        validateFrameHeightMessage(
          { source: fakeWin, data: { type: FRAME_HEIGHT_MSG_TYPE, id: 'f1', height: 20 } },
          fakeWin,
          'f1',
        ),
      ).toBe(FRAME_MIN_HEIGHT);

      expect(
        validateFrameHeightMessage(
          { source: fakeWin, data: { type: FRAME_HEIGHT_MSG_TYPE, id: 'f1', height: 999999 } },
          fakeWin,
          'f1',
        ),
      ).toBe(FRAME_MAX_HEIGHT);
    });
  });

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

  describe('鲁棒高度测量、防反馈循环与 LRU 缓存（T-38）', () => {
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

    it('连续 5 次按固定比例增长（如 vh 反馈循环）时停止继续增长', () => {
      const guard = createHeightLoopGuard(5, 0.05);
      // 首次初始化 200 -> 每次翻倍（ratio=1.0）
      expect(guard.accept(200)).toBe(200);
      expect(guard.accept(400)).toBe(400); // 1
      expect(guard.accept(800)).toBe(800); // 2
      expect(guard.accept(1600)).toBe(1600); // 3
      expect(guard.accept(3200)).toBe(3200); // 4
      // 第 5 次固定比例增长触发锁定，返回 null
      expect(guard.accept(6400)).toBeNull();
      expect(guard.isLocked()).toBe(true);
      expect(guard.accept(12800)).toBeNull();
    });

    it('LRU 缓存超过上限时淘汰最久未访问条目', () => {
      const cache = createLruCache<string, number>(3);
      cache.set('a', 1);
      cache.set('b', 2);
      cache.set('c', 3);
      // 访问 a 使其变为最近使用
      expect(cache.get('a')).toBe(1);
      // 插入 d 应淘汰 b
      cache.set('d', 4);
      expect(cache.has('b')).toBe(false);
      expect(cache.has('a')).toBe(true);
      expect(cache.has('c')).toBe(true);
      expect(cache.has('d')).toBe(true);
      expect(cache.size()).toBe(3);
    });
  });
});
