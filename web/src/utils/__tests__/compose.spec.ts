import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  computeReplyRecipients,
  createDraftAutoSaver,
  createUndoableSend,
  formatSubjectPrefix,
  parseAddressInput,
  sanitizePastedHtml,
} from '@/utils/compose';

describe('parseAddressInput (chips 地址解析)', () => {
  it('支持带显示名与粘贴多个地址（逗号、分号、换行）并识别无效地址', () => {
    const raw =
      '周明远 <mingyuan@acme.cn>, "苏晚晴" <wanqing@acme.cn>; bob@test.local\nnot-an-email';
    const { valid, invalid } = parseAddressInput(raw);

    expect(valid).toEqual([
      { name: '周明远', address: 'mingyuan@acme.cn' },
      { name: '苏晚晴', address: 'wanqing@acme.cn' },
      { address: 'bob@test.local' },
    ]);
    expect(invalid).toEqual(['not-an-email']);
  });
});

describe('computeReplyRecipients (全部回复收件人计算)', () => {
  it('全部回复时去掉自己所有账户地址并去重', () => {
    const detail = {
      from: { name: 'Bob', address: 'bob@test.local' },
      to: [
        { name: 'Alice', address: 'alice@test.local' },
        { name: 'Carol', address: 'carol@test.local' },
      ],
      cc: [
        { name: 'Alice Gmail', address: 'alice@gmail.com' },
        { name: 'Dave', address: 'dave@test.local' },
        { name: 'Bob Dup', address: 'BOB@test.local' },
      ],
    };

    const res = computeReplyRecipients(detail, 'replyAll', ['alice@test.local', 'alice@gmail.com']);

    expect(res.to).toEqual([{ name: 'Bob', address: 'bob@test.local' }]);
    expect(res.cc).toEqual([
      { name: 'Carol', address: 'carol@test.local' },
      { name: 'Dave', address: 'dave@test.local' },
    ]);
  });
});

describe('formatSubjectPrefix (主题前缀防重复叠加)', () => {
  it('回复与转发不会重复叠加 Re:/Fwd:/回复:/转发:', () => {
    expect(formatSubjectPrefix('项目评审', 'reply')).toBe('Re: 项目评审');
    expect(formatSubjectPrefix('Re: 项目评审', 'reply')).toBe('Re: 项目评审');
    expect(formatSubjectPrefix('回复：项目评审', 'replyAll')).toBe('回复：项目评审');
    expect(formatSubjectPrefix('项目评审', 'forward')).toBe('Fwd: 项目评审');
    expect(formatSubjectPrefix('Fwd: 项目评审', 'forward')).toBe('Fwd: 项目评审');
    expect(formatSubjectPrefix('转发: 项目评审', 'forward')).toBe('转发: 项目评审');
  });
});

describe('sanitizePastedHtml (粘贴 HTML 清洗)', () => {
  it('移除 script、style、link、事件属性与 javascript: 链接，保留安全排版标签', () => {
    const dirty =
      '<style>body{color:red}</style><link rel="stylesheet" href="https://evil/a.css"><p onclick="alert(1)" style="color:red">你好 <b>世界</b><script>evil()</script><a href="javascript:alert(2)">坏链</a><a href="https://example.com">好链</a></p>';
    const clean = sanitizePastedHtml(dirty);

    expect(clean).not.toContain('<script');
    expect(clean).not.toContain('<style');
    expect(clean).not.toContain('<link');
    expect(clean).not.toContain('onclick');
    expect(clean).not.toContain('javascript:');
    expect(clean).toContain('<b>世界</b>');
    expect(clean).toContain('href="https://example.com"');
  });
});

describe('createDraftAutoSaver (3s 防抖与 POST -> PUT 切换)', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('首次保存调用 POST，之后调用 PUT 并替换 draftId', async () => {
    const postDraft = vi.fn().mockResolvedValue('draft-1');
    const putDraft = vi.fn().mockResolvedValue('draft-2');
    const onSaved = vi.fn();

    const saver = createDraftAutoSaver({ postDraft, putDraft, onSaved }, 3000);
    saver.schedule();
    vi.advanceTimersByTime(1500);
    saver.schedule(); // 重置防抖
    vi.advanceTimersByTime(2999);
    expect(postDraft).not.toHaveBeenCalled();

    vi.advanceTimersByTime(1);
    await vi.waitFor(() => expect(postDraft).toHaveBeenCalledTimes(1));
    expect(saver.getDraftId()).toBe('draft-1');

    saver.schedule();
    vi.advanceTimersByTime(3000);
    await vi.waitFor(() => expect(putDraft).toHaveBeenCalledWith('draft-1'));
    expect(saver.getDraftId()).toBe('draft-2');
    expect(onSaved).toHaveBeenCalledTimes(2);
  });
});

describe('createUndoableSend (5 秒延迟撤销发送)', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('5 秒内撤销时不调用发送接口；未撤销时 5 秒后真正发送', () => {
    const undo = createUndoableSend(5000);
    const sendFn1 = vi.fn();
    const h1 = undo.schedule(sendFn1);
    vi.advanceTimersByTime(3000);
    expect(h1.cancel()).toBe(true);
    vi.advanceTimersByTime(5000);
    expect(sendFn1).not.toHaveBeenCalled();

    const sendFn2 = vi.fn();
    undo.schedule(sendFn2);
    vi.advanceTimersByTime(4999);
    expect(sendFn2).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(sendFn2).toHaveBeenCalledTimes(1);
  });
});
