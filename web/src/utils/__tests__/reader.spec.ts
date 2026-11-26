import { describe, expect, it } from 'vitest';
import {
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
});
