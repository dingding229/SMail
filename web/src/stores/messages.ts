import { defineStore } from 'pinia';
import { ref } from 'vue';
import {
  ApiError,
  messagesApi,
  type BatchAction,
  type MessageListParams,
  type MessageSummary,
} from '@/api/client';
import { messages as i18n } from '@/i18n/zh-CN';
import { useToastStore } from './toast';

export const useMessagesStore = defineStore('messages', () => {
  const items = ref<MessageSummary[]>([]);
  const nextCursor = ref<string | null>(null);
  const loading = ref(false);
  const loadingMore = ref(false);
  const error = ref<string | null>(null);
  const activeId = ref<string | null>(null);
  const selectedIds = ref<string[]>([]);
  const lastParams = ref<MessageListParams>({});

  function snapshot(): MessageSummary[] {
    return items.value.map((m) => ({ ...m, flags: { ...m.flags } }));
  }

  async function fetchList(params: MessageListParams = {}): Promise<void> {
    lastParams.value = { ...params };
    loading.value = true;
    error.value = null;
    try {
      const res = await messagesApi.list({ ...params, limit: params.limit ?? 50 });
      items.value = Array.isArray(res.items) ? res.items : [];
      nextCursor.value = res.nextCursor ?? null;
      if (activeId.value && !items.value.some((m) => m.id === activeId.value)) {
        activeId.value = items.value[0]?.id ?? null;
      } else if (!activeId.value && items.value.length > 0) {
        activeId.value = items.value[0]?.id ?? null;
      }
    } catch (err) {
      error.value = err instanceof ApiError ? err.message : i18n.inbox.errorTitle;
    } finally {
      loading.value = false;
    }
  }

  async function loadMore(): Promise<void> {
    if (!nextCursor.value || loadingMore.value || loading.value) return;
    loadingMore.value = true;
    try {
      const res = await messagesApi.list({
        ...lastParams.value,
        cursor: nextCursor.value,
        limit: lastParams.value.limit ?? 50,
      });
      const existing = new Set(items.value.map((m) => m.id));
      for (const item of res.items ?? []) {
        if (!existing.has(item.id)) {
          items.value.push(item);
        }
      }
      nextCursor.value = res.nextCursor ?? null;
    } finally {
      loadingMore.value = false;
    }
  }

  function toggleSelect(id: string): void {
    if (selectedIds.value.includes(id)) {
      selectedIds.value = selectedIds.value.filter((x) => x !== id);
    } else {
      selectedIds.value = [...selectedIds.value, id];
    }
  }

  function clearSelection(): void {
    selectedIds.value = [];
  }

  async function patchOptimistic(
    id: string,
    patch: { seen?: boolean; flagged?: boolean; folderId?: string },
  ): Promise<boolean> {
    const toast = useToastStore();
    const prev = snapshot();
    const target = items.value.find((m) => m.id === id);
    if (target) {
      if (patch.seen !== undefined) target.flags.seen = patch.seen;
      if (patch.flagged !== undefined) target.flags.flagged = patch.flagged;
      if (patch.folderId) {
        items.value = items.value.filter((m) => m.id !== id);
      }
    }
    try {
      await messagesApi.patch(id, patch);
      return true;
    } catch {
      items.value = prev;
      toast.show(i18n.inbox.rollbackToast, 'danger');
      return false;
    }
  }

  async function batchOptimistic(
    ids: string[],
    action: BatchAction,
    targetFolderId?: string,
  ): Promise<boolean> {
    if (ids.length === 0) return true;
    const toast = useToastStore();
    const prev = snapshot();
    const idSet = new Set(ids);

    if (action === 'delete' || action === 'archive' || action === 'move' || action === 'markSpam') {
      items.value = items.value.filter((m) => !idSet.has(m.id));
      if (activeId.value && idSet.has(activeId.value)) {
        activeId.value = items.value[0]?.id ?? null;
      }
    } else {
      for (const m of items.value) {
        if (!idSet.has(m.id)) continue;
        if (action === 'markRead') m.flags.seen = true;
        if (action === 'markUnread') m.flags.seen = false;
        if (action === 'star') m.flags.flagged = true;
        if (action === 'unstar') m.flags.flagged = false;
      }
    }

    try {
      const res = await messagesApi.batch({ ids, action, targetFolderId });
      if (res.failed && res.failed.length > 0) {
        items.value = prev;
        toast.show(i18n.inbox.rollbackToast, 'danger');
        return false;
      }
      selectedIds.value = selectedIds.value.filter((id) => !idSet.has(id));
      return true;
    } catch {
      items.value = prev;
      toast.show(i18n.inbox.rollbackToast, 'danger');
      return false;
    }
  }

  return {
    items,
    nextCursor,
    loading,
    loadingMore,
    error,
    activeId,
    selectedIds,
    fetchList,
    loadMore,
    toggleSelect,
    clearSelection,
    patchOptimistic,
    batchOptimistic,
  };
});
