import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { accountsApi, foldersApi, messagesApi } from '@/api/client';
import { useAccountsStore } from '@/stores/accounts';
import { useFoldersStore } from '@/stores/folders';
import { useMessagesStore } from '@/stores/messages';
import { useToastStore } from '@/stores/toast';

describe('useMessagesStore 乐观更新、未读数同步与回滚', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('批量删除失败时回滚列表与未读数并弹出 Toast', async () => {
    const store = useMessagesStore();
    const folders = useFoldersStore();
    const accounts = useAccountsStore();
    const toast = useToastStore();

    folders.items = [
      { id: 'f1', accountId: 'a1', name: 'INBOX', path: 'INBOX', role: 'inbox', unreadCount: 5 },
    ];
    accounts.items = [
      {
        id: 'a1',
        email: 'a@test.local',
        label: 'A',
        authType: 'password',
        status: 'ok',
        unreadCount: 5,
      },
    ];
    store.items = [
      {
        id: 'm1',
        accountId: 'a1',
        folderId: 'f1',
        subject: '测试主题',
        from: { address: 'a@test.local' },
        date: new Date().toISOString(),
        flags: { seen: false, flagged: false },
      },
    ];

    vi.spyOn(messagesApi, 'batch').mockRejectedValueOnce(new Error('network fail'));

    const ok = await store.batchOptimistic(['m1'], 'delete');
    expect(ok).toBe(false);
    expect(store.items).toHaveLength(1);
    expect(folders.unifiedInboxUnread).toBe(5);
    expect(accounts.items[0]?.unreadCount).toBe(5);
    expect(toast.items.length).toBeGreaterThan(0);
  });

  it('标记已读时同步扣减侧栏文件夹与账户未读数并后台刷新', async () => {
    const store = useMessagesStore();
    const folders = useFoldersStore();
    const accounts = useAccountsStore();

    folders.items = [
      { id: 'f1', accountId: 'a1', name: 'INBOX', path: 'INBOX', role: 'inbox', unreadCount: 3 },
    ];
    accounts.items = [
      {
        id: 'a1',
        email: 'a@test.local',
        label: 'A',
        authType: 'password',
        status: 'ok',
        unreadCount: 3,
      },
    ];
    store.items = [
      {
        id: 'm2',
        accountId: 'a1',
        folderId: 'f1',
        subject: '未读同步测试',
        from: { address: 'b@test.local' },
        date: new Date().toISOString(),
        flags: { seen: false, flagged: false },
      },
    ];

    vi.spyOn(messagesApi, 'patch').mockResolvedValueOnce(undefined);
    const foldersSpy = vi.spyOn(foldersApi, 'list').mockResolvedValueOnce(folders.items);
    vi.spyOn(accountsApi, 'list').mockResolvedValueOnce(accounts.items);

    const ok = await store.patchOptimistic('m2', { seen: true });
    expect(ok).toBe(true);
    expect(store.items[0]?.flags.seen).toBe(true);
    expect(folders.unifiedInboxUnread).toBe(2);
    expect(accounts.items[0]?.unreadCount).toBe(2);
    expect(foldersSpy).toHaveBeenCalled();
  });
});
