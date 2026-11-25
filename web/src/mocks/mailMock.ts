import type {
  Account,
  FlagPatch,
  Folder,
  FolderRole,
  MessageDetail,
  MessageSummary,
} from '@/api/client';

const now = Date.now();
const minsAgo = (m: number) => new Date(now - m * 60_000).toISOString();
const daysAgo = (d: number, hour = 14) => {
  const dt = new Date(now - d * 86_400_000);
  dt.setHours(hour, 20, 0, 0);
  return dt.toISOString();
};

const mockAccounts: Account[] = [
  {
    id: 'acc-gmail',
    email: 'lin.chen@gmail.com',
    displayName: '林晨',
    label: '工作 Gmail',
    color: '#2563EB',
    authType: 'password',
    status: 'ok',
    enabled: true,
    unreadCount: 2,
  },
  {
    id: 'acc-qq',
    email: '28491032@qq.com',
    displayName: '林晨',
    label: '个人 QQ',
    color: '#059669',
    authType: 'password',
    status: 'ok',
    enabled: true,
    unreadCount: 1,
  },
  {
    id: 'acc-163',
    email: 'chenlin_dev@163.com',
    displayName: '林晨',
    label: '网易 163',
    color: '#EA580C',
    authType: 'password',
    status: 'ok',
    enabled: true,
    unreadCount: 0,
  },
  {
    id: 'acc-self',
    email: 'me@smail.studio',
    displayName: '林晨',
    label: '自建域名',
    color: '#7C3AED',
    authType: 'password',
    status: 'ok',
    enabled: true,
    unreadCount: 1,
  },
];

const mockFolders: Folder[] = [
  {
    id: 'f-gmail-inbox',
    accountId: 'acc-gmail',
    name: '收件箱',
    path: 'INBOX',
    role: 'inbox',
    unreadCount: 2,
    totalCount: 14,
    selectable: true,
  },
  {
    id: 'f-gmail-sent',
    accountId: 'acc-gmail',
    name: '已发送',
    path: '[Gmail]/Sent Mail',
    role: 'sent',
    unreadCount: 0,
    totalCount: 6,
    selectable: true,
  },
  {
    id: 'f-gmail-archive',
    accountId: 'acc-gmail',
    name: '归档',
    path: '[Gmail]/All Mail',
    role: 'archive',
    unreadCount: 0,
    totalCount: 20,
    selectable: true,
  },
  {
    id: 'f-gmail-trash',
    accountId: 'acc-gmail',
    name: '回收站',
    path: '[Gmail]/Trash',
    role: 'trash',
    unreadCount: 0,
    totalCount: 2,
    selectable: true,
  },
  {
    id: 'f-qq-inbox',
    accountId: 'acc-qq',
    name: '收件箱',
    path: 'INBOX',
    role: 'inbox',
    unreadCount: 1,
    totalCount: 8,
    selectable: true,
  },
  {
    id: 'f-qq-archive',
    accountId: 'acc-qq',
    name: '归档',
    path: 'Archive',
    role: 'archive',
    unreadCount: 0,
    totalCount: 5,
    selectable: true,
  },
  {
    id: 'f-163-inbox',
    accountId: 'acc-163',
    name: '收件箱',
    path: 'INBOX',
    role: 'inbox',
    unreadCount: 0,
    totalCount: 4,
    selectable: true,
  },
  {
    id: 'f-self-inbox',
    accountId: 'acc-self',
    name: '收件箱',
    path: 'INBOX',
    role: 'inbox',
    unreadCount: 1,
    totalCount: 3,
    selectable: true,
  },
];

const mockDetails: MessageDetail[] = [
  {
    id: 'msg-1',
    accountId: 'acc-gmail',
    folderId: 'f-gmail-inbox',
    threadId: 'thread-q4',
    subject: 'Q4 架构评审结论与 SMail v1.0 里程碑排期确认',
    from: { name: '周明远', address: 'mingyuan.zhou@acme-tech.cn' },
    to: [{ name: '林晨', address: 'lin.chen@gmail.com' }],
    cc: [{ name: '苏晚晴', address: 'wanqing.su@acme-tech.cn' }],
    date: minsAgo(15),
    snippet:
      '林晨你好，附件是今晚评审会的最终纪要和接口契约变更说明，请重点确认 IMAP 同步策略与安全渲染部分…',
    flags: { seen: false, flagged: true, answered: false, draft: false },
    hasAttachments: true,
    hasRemoteImages: true,
    size: 2304000,
    html: '<div style="font-family:sans-serif;line-height:1.7;color:#111827"><p>林晨你好，</p><p>今晚的 Q4 架构评审已经顺利结束，团队对 SMail 单镜像部署与多邮箱聚合方案一致通过。以下三点请明天中午前确认：</p><ul><li><strong>统一收件箱</strong>：列表左侧 3px 账户色条 + 账户标签双重标识。</li><li><strong>安全正文渲染</strong>：使用不带 allow-scripts 和 allow-same-origin 的 sandbox iframe + CSP。</li><li><strong>全平台响应</strong>：桌面三栏、平板两栏抽屉、手机单栏推入。</li></ul><p>祝好，<br/>周明远</p></div>',
    text: '林晨你好，今晚的 Q4 架构评审已经顺利结束。',
    attachments: [
      {
        id: 'att-1',
        filename: 'SMail-v1.0-排期.pdf',
        contentType: 'application/pdf',
        size: 1468006,
        inline: false,
      },
      {
        id: 'att-2',
        filename: '评审白板快照.png',
        contentType: 'image/png',
        size: 655360,
        inline: false,
      },
      {
        id: 'att-3',
        filename: 'Q4评审纪要.docx',
        contentType: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        size: 190464,
        inline: false,
      },
    ],
  },
  {
    id: 'msg-1-prev',
    accountId: 'acc-gmail',
    folderId: 'f-gmail-sent',
    threadId: 'thread-q4',
    subject: 'Re: Q4 架构评审结论与 SMail v1.0 里程碑排期确认',
    from: { name: '林晨', address: 'lin.chen@gmail.com' },
    to: [{ name: '周明远', address: 'mingyuan.zhou@acme-tech.cn' }],
    date: minsAgo(180),
    snippet: '已整理好 10 色账户色板与移动端 390px 断点规范，今晚会上同步…',
    flags: { seen: true, flagged: false, answered: true, draft: false },
    hasAttachments: false,
    hasRemoteImages: false,
    html: '<p>明远，我已经把 10 色账户色板和桌面/平板/手机三套布局稿整理完毕，今晚 20:00 会议直接过一遍即可。</p>',
    text: '明远，我已经把 10 色账户色板整理完毕。',
    attachments: [],
  },
  {
    id: 'msg-2',
    accountId: 'acc-qq',
    folderId: 'f-qq-inbox',
    threadId: 'thread-cmb',
    subject: '您 2026 年 11 月信用卡电子对账单已生成',
    from: { name: '招商银行电子账单', address: 'bill@cmbchina.com' },
    to: [{ name: '林晨', address: '28491032@qq.com' }],
    date: minsAgo(95),
    snippet:
      '尊敬的持卡人：本期账单日为 11 月 25 日，最后还款日为 12 月 13 日，本期应还金额人民币 4,280.50 元…',
    flags: { seen: false, flagged: false, answered: false, draft: false },
    hasAttachments: true,
    hasRemoteImages: true,
    size: 319488,
    html: '<p>尊敬的持卡人，您好：</p><p>您的 2026 年 11 月个人信用卡电子账单已生成，本期应还金额为 <strong>¥4,280.50</strong>，最后还款日为 2026 年 12 月 13 日。</p>',
    text: '您的 2026 年 11 月个人信用卡电子账单已生成。',
    attachments: [
      {
        id: 'att-cmb',
        filename: 'CMB-202611-Statement.pdf',
        contentType: 'application/pdf',
        size: 319488,
        inline: false,
      },
    ],
  },
  {
    id: 'msg-3',
    accountId: 'acc-self',
    folderId: 'f-self-inbox',
    threadId: 'thread-cf',
    subject: '[续费成功] 域名 smail.studio 已自动续费 1 年',
    from: { name: 'Cloudflare Billing', address: 'billing@notify.cloudflare.com' },
    to: [{ name: '林晨', address: 'me@smail.studio' }],
    date: minsAgo(240),
    snippet:
      'Your domain smail.studio has been renewed through Nov 25, 2027. Invoice #INV-2026-88412 is attached…',
    flags: { seen: false, flagged: true, answered: false, draft: false },
    hasAttachments: true,
    hasRemoteImages: false,
    size: 96256,
    html: '<p>您好，您的自建邮局域名 <code>smail.studio</code> 已完成年度自动续费，有效期延长至 2027 年 11 月 25 日。</p>',
    text: '您的自建邮局域名 smail.studio 已完成年度自动续费。',
    attachments: [
      {
        id: 'att-cf',
        filename: 'INV-2026-88412.pdf',
        contentType: 'application/pdf',
        size: 96256,
        inline: false,
      },
    ],
  },
  {
    id: 'msg-4',
    accountId: 'acc-163',
    folderId: 'f-163-inbox',
    threadId: 'thread-gh',
    subject: '[smail-app/smail] Pull Request #42: feat(imap): 支持 163 邮箱 RFC 2971 ID 扩展',
    from: { name: 'GitHub', address: 'notifications@github.com' },
    to: [{ name: '林晨', address: 'chenlin_dev@163.com' }],
    date: daysAgo(1, 16),
    snippet:
      'codex-bot requested your review on #42. All 28 integration tests against Dovecot passed in 4.2s…',
    flags: { seen: true, flagged: false, answered: false, draft: false },
    hasAttachments: false,
    hasRemoteImages: false,
    size: 18432,
    html: '<p>codex-bot 提交了 Pull Request #42，所有 28 项集成测试均已通过。</p>',
    text: 'codex-bot 提交了 Pull Request #42。',
    attachments: [],
  },
  {
    id: 'msg-5',
    accountId: 'acc-gmail',
    folderId: 'f-gmail-inbox',
    threadId: 'thread-pwa',
    subject: 'Re: PWA 应用图标与暗色模式对比度复核',
    from: { name: '苏晚晴（产品设计）', address: 'wanqing.su@acme-tech.cn' },
    to: [{ name: '林晨', address: 'lin.chen@gmail.com' }],
    date: daysAgo(3, 19),
    snippet:
      '暗色模式下的三级文字调亮到 #94A3B8 后阅读舒适度提升很明显，maskable 图标安全区我也确认没问题…',
    flags: { seen: true, flagged: true, answered: true, draft: false },
    hasAttachments: false,
    hasRemoteImages: false,
    size: 12288,
    html: '<p>林晨，暗色模式下的三级文字对比度已达到 6.2:1，完全满足 WCAG AA 标准。</p>',
    text: '暗色模式下的三级文字对比度已达到 6.2:1。',
    attachments: [],
  },
];

let stateMessages = mockDetails.map((m) => ({ ...m, flags: { ...m.flags } }));

function toSummary(m: MessageDetail): MessageSummary {
  return {
    id: m.id,
    accountId: m.accountId,
    folderId: m.folderId,
    threadId: m.threadId,
    subject: m.subject,
    from: m.from,
    to: m.to,
    date: m.date,
    snippet: m.snippet,
    flags: { ...m.flags },
    hasAttachments: m.hasAttachments,
    size: m.size,
  };
}

export const mockMailApi = {
  async listAccounts(): Promise<Account[]> {
    return mockAccounts.map((a) => ({ ...a }));
  },
  async listFolders(accountId?: string): Promise<Folder[]> {
    return mockFolders
      .filter((f) => !accountId || f.accountId === accountId)
      .map((f) => ({ ...f }));
  },
  async listMessages(params: {
    accountId?: string;
    folderId?: string;
    role?: FolderRole;
    q?: string;
    unread?: boolean;
    starred?: boolean;
    hasAttachments?: boolean;
  }): Promise<{ items: MessageSummary[]; nextCursor: string | null }> {
    const roleFolderIds = params.role
      ? new Set(mockFolders.filter((f) => f.role === params.role).map((f) => f.id))
      : null;

    const q = params.q?.trim().toLowerCase();
    const filtered = stateMessages
      .filter((m) => {
        if (params.accountId && m.accountId !== params.accountId) return false;
        if (params.folderId && m.folderId !== params.folderId) return false;
        if (!params.folderId && roleFolderIds && !roleFolderIds.has(m.folderId)) return false;
        if (params.unread && m.flags.seen) return false;
        if (params.starred && !m.flags.flagged) return false;
        if (params.hasAttachments && !m.hasAttachments) return false;
        if (q) {
          const hay =
            `${m.subject} ${m.from.name ?? ''} ${m.from.address} ${m.snippet ?? ''}`.toLowerCase();
          if (!hay.includes(q)) return false;
        }
        return true;
      })
      .sort((a, b) => Date.parse(b.date) - Date.parse(a.date));

    return { items: filtered.map(toSummary), nextCursor: null };
  },
  async getMessage(id: string, allowRemoteImages?: boolean): Promise<MessageDetail> {
    const found = stateMessages.find((m) => m.id === id) ?? stateMessages[0];
    if (!found) {
      throw new Error('邮件不存在');
    }
    return {
      ...found,
      flags: { ...found.flags },
      hasRemoteImages: allowRemoteImages ? false : found.hasRemoteImages,
    };
  },
  async patchMessage(id: string, patch: FlagPatch): Promise<void> {
    const target = stateMessages.find((m) => m.id === id);
    if (!target) return;
    if (patch.seen !== undefined) target.flags.seen = patch.seen;
    if (patch.flagged !== undefined) target.flags.flagged = patch.flagged;
    if (patch.folderId) target.folderId = patch.folderId;
  },
  async deleteMessage(id: string): Promise<void> {
    stateMessages = stateMessages.filter((m) => m.id !== id);
  },
  async getThread(id: string): Promise<MessageSummary[]> {
    const target = stateMessages.find((m) => m.id === id);
    if (!target?.threadId) return target ? [toSummary(target)] : [];
    return stateMessages
      .filter((m) => m.threadId === target.threadId)
      .sort((a, b) => Date.parse(b.date) - Date.parse(a.date))
      .map(toSummary);
  },
  async batch(payload: {
    ids: string[];
    action:
      'markRead' | 'markUnread' | 'star' | 'unstar' | 'delete' | 'move' | 'archive' | 'markSpam';
    targetFolderId?: string;
  }): Promise<{ succeeded: string[]; failed: { id: string; error: string }[] }> {
    const idSet = new Set(payload.ids);
    if (payload.action === 'delete' || payload.action === 'archive') {
      stateMessages = stateMessages.filter((m) => !idSet.has(m.id));
    } else {
      for (const m of stateMessages) {
        if (!idSet.has(m.id)) continue;
        if (payload.action === 'markRead') m.flags.seen = true;
        if (payload.action === 'markUnread') m.flags.seen = false;
        if (payload.action === 'star') m.flags.flagged = true;
        if (payload.action === 'unstar') m.flags.flagged = false;
        if (payload.action === 'move' && payload.targetFolderId)
          m.folderId = payload.targetFolderId;
      }
    }
    return { succeeded: [...payload.ids], failed: [] };
  },
};
