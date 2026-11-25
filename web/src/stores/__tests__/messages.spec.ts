import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { messagesApi } from '@/api/client';
import { useMessagesStore } from '@/stores/messages';
import { useToastStore } from '@/stores/toast';

describe('useMessagesStore 乐观更新与回滚', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('批量删除失败时回滚列表并弹出 Toast', async () => {
    const store = useMessagesStore();
    const toast = useToastStore();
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
    expect(store.items[0]?.id).toBe('m1');
    expect(toast.items.length).toBeGreaterThan(0);
  });

  it('单封星标更新成功时保持乐观结果', async () => {
    const store = useMessagesStore();
    store.items = [
      {
        id: 'm2',
        accountId: 'a1',
        folderId: 'f1',
        subject: '星标测试',
        from: { address: 'b@test.local' },
        date: new Date().toISOString(),
        flags: { seen: true, flagged: false },
      },
    ];

    vi.spyOn(messagesApi, 'patch').mockResolvedValueOnce(undefined);

    const ok = await store.patchOptimistic('m2', { flagged: true });
    expect(ok).toBe(true);
    expect(store.items[0]?.flags.flagged).toBe(true);
  });
});
