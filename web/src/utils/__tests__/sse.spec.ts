import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Folder, MessageSummary } from '@/api/client';
import { useAccountsStore } from '@/stores/accounts';
import { useFoldersStore } from '@/stores/folders';
import { useMessagesStore } from '@/stores/messages';
import { createSseManager, matchesListParams, type EventSourceLike } from '@/utils/sse';

class FakeEventSource implements EventSourceLike {
  listeners = new Map<string, Array<(ev: MessageEvent<string>) => void>>();
  closed = false;

  addEventListener(type: string, listener: (ev: MessageEvent<string>) => void): void {
    const arr = this.listeners.get(type) ?? [];
    arr.push(listener);
    this.listeners.set(type, arr);
  }

  emit(type: string, payload: unknown): void {
    const ev = { data: JSON.stringify(payload) } as MessageEvent<string>;
    for (const fn of this.listeners.get(type) ?? []) {
      fn(ev);
    }
  }

  close(): void {
    this.closed = true;
  }
}

const sampleMsg: MessageSummary = {
  id: 'm-new',
  accountId: 'acc-1',
  folderId: 'f-inbox',
  subject: '实时新邮件',
  from: { name: 'Bob', address: 'bob@test.local' },
  date: '2026-11-26T03:00:00Z',
  snippet: '你好，这是一封实时测试邮件',
  flags: { seen: false, flagged: false, answered: false, draft: false },
  hasAttachments: false,
};

describe('SSE 实时事件与可见性管理', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('按筛选条件匹配新邮件并映射到 messages / folders / accounts store，含 reset', () => {
    const accountsStore = useAccountsStore();
    const foldersStore = useFoldersStore();
    const messagesStore = useMessagesStore();

    accountsStore.items = [
      {
        id: 'acc-1',
        email: 'alice@test.local',
        label: 'Alice',
        authType: 'password',
        status: 'ok',
        unreadCount: 1,
      },
    ];
    const inboxFolder: Folder = {
      id: 'f-inbox',
      accountId: 'acc-1',
      name: '收件箱',
      path: 'INBOX',
      role: 'inbox',
      unreadCount: 1,
    };
    foldersStore.items = [inboxFolder];
    messagesStore.lastParams = { role: 'inbox' };

    expect(matchesListParams(sampleMsg, { role: 'inbox' }, 'inbox')).toBe(true);
    expect(matchesListParams(sampleMsg, { role: 'sent' }, 'inbox')).toBe(false);
    expect(matchesListParams(sampleMsg, { starred: true }, 'inbox')).toBe(false);

    let fakeEs: FakeEventSource | null = null;
    const onReset = vi.fn();

    const mgr = createSseManager(
      {
        onMessageNew: (msg) => {
          const f = foldersStore.items.find((x) => x.id === msg.folderId);
          messagesStore.applyNewMessage(msg, f?.role);
        },
        onMessageUpdated: ({ id, flags }) => messagesStore.applyMessageUpdated(id, flags),
        onMessageDeleted: ({ id }) => messagesStore.applyMessageDeleted(id),
        onFolderUpdated: (folder) => foldersStore.upsertFolder(folder),
        onAccountStatus: ({ id, status, lastError }) =>
          accountsStore.updateAccountStatus(id, status, lastError),
        onSyncProgress: () => undefined,
        onReset,
        onReconnectRefresh: () => undefined,
      },
      {
        createSource: () => {
          fakeEs = new FakeEventSource();
          return fakeEs;
        },
      },
    );

    mgr.start();
    expect(fakeEs).not.toBeNull();

    // message.new
    messagesStore.isScrolledDown = true;
    fakeEs!.emit('message.new', sampleMsg);
    expect(messagesStore.items.map((m) => m.id)).toEqual(['m-new']);
    expect(messagesStore.pendingNewCount).toBe(1);

    // message.updated
    fakeEs!.emit('message.updated', { id: 'm-new', flags: { seen: true, flagged: true } });
    expect(messagesStore.items[0]?.flags.seen).toBe(true);
    expect(messagesStore.items[0]?.flags.flagged).toBe(true);

    // folder.updated
    fakeEs!.emit('folder.updated', { ...inboxFolder, unreadCount: 2 });
    expect(foldersStore.items[0]?.unreadCount).toBe(2);

    // account.status -> auth_error
    fakeEs!.emit('account.status', { id: 'acc-1', status: 'auth_error', lastError: '密码错误' });
    expect(accountsStore.items[0]?.status).toBe('auth_error');
    expect(accountsStore.items[0]?.lastError).toBe('密码错误');

    // message.deleted
    fakeEs!.emit('message.deleted', { id: 'm-new' });
    expect(messagesStore.items).toHaveLength(0);

    // reset
    fakeEs!.emit('reset', {});
    expect(onReset).toHaveBeenCalledTimes(1);

    mgr.stop();
  });

  it('页面不可见超过 5 分钟断开 SSE，重新可见时恢复连接并触发全量刷新', () => {
    const sources: FakeEventSource[] = [];
    const onReconnectRefresh = vi.fn();

    const mgr = createSseManager(
      {
        onMessageNew: () => undefined,
        onMessageUpdated: () => undefined,
        onMessageDeleted: () => undefined,
        onFolderUpdated: () => undefined,
        onAccountStatus: () => undefined,
        onSyncProgress: () => undefined,
        onReset: () => undefined,
        onReconnectRefresh,
      },
      {
        hiddenDisconnectMs: 5 * 60 * 1000,
        createSource: () => {
          const es = new FakeEventSource();
          sources.push(es);
          return es;
        },
      },
    );

    mgr.start();
    expect(mgr.isConnected()).toBe(true);
    expect(sources).toHaveLength(1);

    // 不可见 4 分钟仍保持连接
    mgr.handleVisibilityChange(true);
    vi.advanceTimersByTime(4 * 60 * 1000);
    expect(mgr.isConnected()).toBe(true);
    expect(sources[0]?.closed).toBe(false);

    // 满 5 分钟后自动断开
    vi.advanceTimersByTime(60 * 1000);
    expect(mgr.isConnected()).toBe(false);
    expect(sources[0]?.closed).toBe(true);

    // 页面重新可见时重连并刷新
    mgr.handleVisibilityChange(false);
    expect(mgr.isConnected()).toBe(true);
    expect(sources).toHaveLength(2);
    expect(onReconnectRefresh).toHaveBeenCalledTimes(1);

    mgr.stop();
  });
});
