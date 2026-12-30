import { defineStore } from 'pinia';
import { ref } from 'vue';
import {
  ApiError,
  messagesApi,
  type BatchAction,
  type FolderRole,
  type LatestOtp,
  type MessageDetail,
  type MessageListParams,
  type MessageSummary,
} from '@/api/client';
import { messages as i18n } from '@/i18n/zh-CN';
import { createOtpDismissTracker, getOtpCountdown } from '@/utils/otp';
import { createLruCache } from '@/utils/reader';
import { matchesListParams, type SseMessageUpdatedEvent } from '@/utils/sse';
import { useAccountsStore } from './accounts';
import { useFoldersStore } from './folders';
import { usePreferencesStore } from './preferences';
import { useToastStore } from './toast';

export const useMessagesStore = defineStore('messages', () => {
  const items = ref<MessageSummary[]>([]);
  const nextCursor = ref<string | null>(null);
  const loading = ref(false);
  const loadingMore = ref(false);
  const loadMoreError = ref<string | null>(null);
  const error = ref<string | null>(null);
  const activeId = ref<string | null>(null);
  const activeSelectionSource = ref<'auto' | 'user'>('auto');
  const selectedIds = ref<string[]>([]);
  const lastParams = ref<MessageListParams>({});
  const pendingNewCount = ref(0);
  const isScrolledDown = ref(false);
  const latestOtp = ref<LatestOtp | null>(null);
  const otpDismiss = createOtpDismissTracker();

  let listRequestSeq = 0;

  // 邮件详情 LRU 缓存（最多 30 封）与空闲单并发预取
  const detailCache = createLruCache<string, MessageDetail>(30);
  let prefetchCancel: (() => void) | null = null;
  let prefetchRunning = false;
  let prefetchSeq = 0;

  function detailCacheKey(id: string, allowRemoteImages: boolean): string {
    return `${id}:${allowRemoteImages ? '1' : '0'}`;
  }

  function getCachedDetail(id: string, allowRemoteImages = false): MessageDetail | undefined {
    return detailCache.get(detailCacheKey(id, allowRemoteImages));
  }

  function setCachedDetail(detail: MessageDetail, allowRemoteImages = false): void {
    detailCache.set(detailCacheKey(detail.id, allowRemoteImages), detail);
  }

  function invalidateDetail(id: string): void {
    detailCache.delete(detailCacheKey(id, false));
    detailCache.delete(detailCacheKey(id, true));
  }

  function updateCachedDetail(
    id: string,
    patch: { flags?: Partial<MessageDetail['flags']>; otp?: MessageDetail['otp'] },
  ): void {
    for (const allow of [false, true]) {
      const key = detailCacheKey(id, allow);
      const cached = detailCache.get(key);
      if (cached) {
        if (patch.flags) {
          cached.flags = { ...cached.flags, ...patch.flags };
        }
        if (patch.otp !== undefined) {
          cached.otp = patch.otp;
        }
      }
    }
  }

  function shouldSkipPrefetch(): boolean {
    if (typeof navigator === 'undefined') return false;
    if (navigator.onLine === false) return true;
    const conn = (navigator as Navigator & { connection?: { saveData?: boolean } }).connection;
    if (conn?.saveData) return true;
    return false;
  }

  function scheduleIdle(fn: () => void): () => void {
    if (typeof window !== 'undefined' && typeof window.requestIdleCallback === 'function') {
      const id = window.requestIdleCallback(() => fn(), { timeout: 1500 });
      return () => window.cancelIdleCallback(id);
    }
    const timer = setTimeout(fn, 120);
    return () => clearTimeout(timer);
  }

  function cancelAdjacentPrefetch(): void {
    prefetchSeq += 1;
    prefetchCancel?.();
    prefetchCancel = null;
  }

  function prefetchAdjacent(currentId: string, allowRemoteImages = false): void {
    cancelAdjacentPrefetch();
    if (shouldSkipPrefetch()) return;

    const idx = items.value.findIndex((m) => m.id === currentId);
    if (idx < 0) return;

    const candidates = [items.value[idx + 1]?.id, items.value[idx - 1]?.id].filter(
      (id): id is string =>
        Boolean(id) && !detailCache.has(detailCacheKey(id as string, allowRemoteImages)),
    );
    if (candidates.length === 0) return;

    const seq = prefetchSeq;
    prefetchCancel = scheduleIdle(() => {
      prefetchCancel = null;
      if (seq !== prefetchSeq || prefetchRunning || shouldSkipPrefetch()) return;

      void (async () => {
        prefetchRunning = true;
        try {
          for (const id of candidates) {
            if (seq !== prefetchSeq || shouldSkipPrefetch()) break;
            if (detailCache.has(detailCacheKey(id, allowRemoteImages))) continue;
            try {
              const data = await messagesApi.get(id, allowRemoteImages);
              if (seq === prefetchSeq) {
                setCachedDetail(data, allowRemoteImages);
              }
            } catch {
              // 预取失败静默忽略
            }
          }
        } finally {
          prefetchRunning = false;
        }
      })();
    });
  }

  function syncLatestOtpFromMessage(msg: MessageSummary): void {
    const prefs = usePreferencesStore();
    if (!prefs.otpExtraction || !msg.otp) return;
    if (otpDismiss.isDismissed(msg.id)) return;
    if (getOtpCountdown(msg.otp.expiresAt).expired) return;
    latestOtp.value = {
      messageId: msg.id,
      accountId: msg.accountId,
      from: msg.from,
      subject: msg.subject,
      otp: msg.otp,
      receivedAt: msg.date,
    };
  }

  async function fetchLatestOtp(): Promise<void> {
    const prefs = usePreferencesStore();
    if (!prefs.otpExtraction) {
      latestOtp.value = null;
      return;
    }
    try {
      const res = await messagesApi.getLatestOtp();
      if (
        !res ||
        otpDismiss.isDismissed(res.messageId) ||
        getOtpCountdown(res.otp.expiresAt).expired
      ) {
        latestOtp.value = null;
        return;
      }
      latestOtp.value = res;
    } catch {
      // 非关键轮询，静默降级
    }
  }

  function dismissLatestOtp(): void {
    if (latestOtp.value) {
      otpDismiss.dismiss(latestOtp.value.messageId);
      latestOtp.value = null;
    }
  }

  function snapshot(): MessageSummary[] {
    return items.value.map((m) => ({ ...m, flags: { ...m.flags } }));
  }

  function applyUnreadDeltas(
    deltas: { folderId: string; accountId: string; delta: number }[],
  ): void {
    const foldersStore = useFoldersStore();
    const accountsStore = useAccountsStore();
    for (const d of deltas) {
      foldersStore.adjustUnread(d.folderId, d.delta);
      accountsStore.adjustUnread(d.accountId, d.delta);
    }
  }

  function refreshCountsInBackground(): void {
    const foldersStore = useFoldersStore();
    const accountsStore = useAccountsStore();
    void foldersStore.fetchFolders(true);
    void accountsStore.fetchAccounts(true);
  }

  function setActive(id: string | null, source: 'auto' | 'user' = 'user'): void {
    activeId.value = id;
    activeSelectionSource.value = source;
  }

  /**
   * 当当前选中的邮件被归档/删除/移出时，优先顺延到列表中的下一封；
   * 若已是末尾则选择上一封；列表为空则返回 null。
   */
  function pickNextActiveId(
    prevItems: MessageSummary[],
    removedSet: Set<string>,
    currentActiveId: string | null,
  ): string | null {
    if (!currentActiveId || !removedSet.has(currentActiveId)) {
      return currentActiveId;
    }
    const oldIdx = prevItems.findIndex((m) => m.id === currentActiveId);
    if (oldIdx >= 0) {
      for (let i = oldIdx + 1; i < prevItems.length; i += 1) {
        const candidate = prevItems[i];
        if (candidate && !removedSet.has(candidate.id)) {
          return candidate.id;
        }
      }
      for (let i = oldIdx - 1; i >= 0; i -= 1) {
        const candidate = prevItems[i];
        if (candidate && !removedSet.has(candidate.id)) {
          return candidate.id;
        }
      }
      return null;
    }
    return prevItems.find((m) => !removedSet.has(m.id))?.id ?? null;
  }

  async function fetchList(params: MessageListParams = {}): Promise<void> {
    const prefs = usePreferencesStore();
    const seq = ++listRequestSeq;
    const limit = params.limit ?? prefs.pageSize ?? 50;
    lastParams.value = { ...params, limit };
    loading.value = true;
    loadingMore.value = false;
    loadMoreError.value = null;
    error.value = null;
    pendingNewCount.value = 0;
    try {
      const res = await messagesApi.list({
        ...params,
        limit,
      });
      if (seq !== listRequestSeq) return;
      items.value = Array.isArray(res.items) ? res.items : [];
      nextCursor.value = res.nextCursor ?? null;
      if (activeId.value && !items.value.some((m) => m.id === activeId.value)) {
        setActive(items.value[0]?.id ?? null, 'auto');
      } else if (!activeId.value && items.value.length > 0) {
        setActive(items.value[0]?.id ?? null, 'auto');
      }
    } catch (err) {
      if (seq !== listRequestSeq) return;
      error.value = err instanceof ApiError ? err.message : i18n.inbox.errorTitle;
    } finally {
      if (seq === listRequestSeq) {
        loading.value = false;
      }
    }
  }

  async function refreshCurrent(): Promise<void> {
    await fetchList(lastParams.value);
  }

  function applyNewMessage(msg: MessageSummary, folderRole?: FolderRole): void {
    syncLatestOtpFromMessage(msg);
    if (!matchesListParams(msg, lastParams.value, folderRole)) return;
    if (items.value.some((m) => m.id === msg.id)) return;
    items.value = [msg, ...items.value];
    if (!activeId.value) {
      setActive(msg.id, 'auto');
    }
    if (isScrolledDown.value) {
      pendingNewCount.value += 1;
    }
  }

  function applyMessageUpdated(payload: SseMessageUpdatedEvent): void {
    const target = items.value.find((m) => m.id === payload.id);
    if (target) {
      if (payload.flags) {
        target.flags = { ...target.flags, ...payload.flags };
      }
      if (payload.snippet !== undefined) {
        target.snippet = payload.snippet;
      }
      if (payload.otp !== undefined) {
        target.otp = payload.otp;
        if (payload.otp) {
          syncLatestOtpFromMessage(target);
        }
      }
    }
    updateCachedDetail(payload.id, { flags: payload.flags, otp: payload.otp });
  }

  function applyMessageDeleted(id: string): void {
    invalidateDetail(id);
    if (latestOtp.value?.messageId === id) {
      latestOtp.value = null;
    }
    if (!items.value.some((m) => m.id === id)) return;
    const prevItems = items.value;
    const removedSet = new Set([id]);
    items.value = prevItems.filter((m) => m.id !== id);
    selectedIds.value = selectedIds.value.filter((x) => x !== id);
    if (activeId.value === id) {
      setActive(pickNextActiveId(prevItems, removedSet, activeId.value), 'auto');
    }
  }

  function clearPendingNew(): void {
    pendingNewCount.value = 0;
  }

  async function loadMore(): Promise<void> {
    if (!nextCursor.value || loadingMore.value || loading.value) return;
    const prefs = usePreferencesStore();
    const seq = listRequestSeq;
    const cursor = nextCursor.value;
    const limit = lastParams.value.limit ?? prefs.pageSize ?? 50;
    loadingMore.value = true;
    loadMoreError.value = null;
    try {
      const res = await messagesApi.list({
        ...lastParams.value,
        cursor,
        limit,
      });
      if (seq !== listRequestSeq) return;
      const existing = new Set(items.value.map((m) => m.id));
      for (const item of res.items ?? []) {
        if (!existing.has(item.id)) {
          items.value.push(item);
        }
      }
      nextCursor.value = res.nextCursor ?? null;
    } catch (err) {
      if (seq !== listRequestSeq) return;
      loadMoreError.value = err instanceof ApiError ? err.message : i18n.inbox.loadMoreError;
    } finally {
      if (seq === listRequestSeq) {
        loadingMore.value = false;
      }
    }
  }

  function toggleSelect(id: string): void {
    if (selectedIds.value.includes(id)) {
      selectedIds.value = selectedIds.value.filter((x) => x !== id);
    } else {
      selectedIds.value = [...selectedIds.value, id];
    }
  }

  function selectAllLoaded(): void {
    selectedIds.value = items.value.map((m) => m.id);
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
    const deltas: { folderId: string; accountId: string; delta: number }[] = [];
    const target = items.value.find((m) => m.id === id);

    if (target) {
      const wasUnread = !target.flags.seen;
      if (patch.seen !== undefined && patch.seen === wasUnread) {
        deltas.push({
          folderId: target.folderId,
          accountId: target.accountId,
          delta: patch.seen ? -1 : 1,
        });
      }
      if (patch.folderId && patch.folderId !== target.folderId && wasUnread) {
        deltas.push({ folderId: target.folderId, accountId: target.accountId, delta: -1 });
      }
      if (patch.seen !== undefined) target.flags.seen = patch.seen;
      if (patch.flagged !== undefined) target.flags.flagged = patch.flagged;
      if (patch.folderId) {
        const prevItems = items.value;
        const removedSet = new Set([id]);
        items.value = prevItems.filter((m) => m.id !== id);
        invalidateDetail(id);
        if (activeId.value === id) {
          setActive(pickNextActiveId(prevItems, removedSet, activeId.value), 'auto');
        }
      } else {
        updateCachedDetail(id, {
          flags: {
            ...(patch.seen !== undefined ? { seen: patch.seen } : {}),
            ...(patch.flagged !== undefined ? { flagged: patch.flagged } : {}),
          },
        });
      }
      applyUnreadDeltas(deltas);
    }

    try {
      await messagesApi.patch(id, patch);
      if (deltas.length > 0 || patch.folderId) {
        refreshCountsInBackground();
      }
      return true;
    } catch {
      items.value = prev;
      applyUnreadDeltas(deltas.map((d) => ({ ...d, delta: -d.delta })));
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
    const deltas: { folderId: string; accountId: string; delta: number }[] = [];

    for (const m of items.value) {
      if (!idSet.has(m.id)) continue;
      const wasUnread = !m.flags.seen;
      if (action === 'markRead' && wasUnread) {
        deltas.push({ folderId: m.folderId, accountId: m.accountId, delta: -1 });
      } else if (action === 'markUnread' && !wasUnread) {
        deltas.push({ folderId: m.folderId, accountId: m.accountId, delta: 1 });
      } else if (
        (action === 'delete' ||
          action === 'archive' ||
          action === 'move' ||
          action === 'markSpam') &&
        wasUnread
      ) {
        deltas.push({ folderId: m.folderId, accountId: m.accountId, delta: -1 });
      }
    }

    if (action === 'delete' || action === 'archive' || action === 'move' || action === 'markSpam') {
      const prevItems = items.value;
      const nextActive = pickNextActiveId(prevItems, idSet, activeId.value);
      items.value = prevItems.filter((m) => !idSet.has(m.id));
      for (const id of ids) {
        invalidateDetail(id);
      }
      if (latestOtp.value && idSet.has(latestOtp.value.messageId)) {
        latestOtp.value = null;
      }
      if (activeId.value && idSet.has(activeId.value)) {
        setActive(nextActive, 'auto');
      }
    } else {
      for (const m of items.value) {
        if (!idSet.has(m.id)) continue;
        if (action === 'markRead') {
          m.flags.seen = true;
          updateCachedDetail(m.id, { flags: { seen: true } });
        }
        if (action === 'markUnread') {
          m.flags.seen = false;
          updateCachedDetail(m.id, { flags: { seen: false } });
        }
        if (action === 'star') {
          m.flags.flagged = true;
          updateCachedDetail(m.id, { flags: { flagged: true } });
        }
        if (action === 'unstar') {
          m.flags.flagged = false;
          updateCachedDetail(m.id, { flags: { flagged: false } });
        }
      }
    }

    applyUnreadDeltas(deltas);

    try {
      const res = await messagesApi.batch({ ids, action, targetFolderId });
      if (res.failed && res.failed.length > 0) {
        items.value = prev;
        applyUnreadDeltas(deltas.map((d) => ({ ...d, delta: -d.delta })));
        toast.show(i18n.inbox.rollbackToast, 'danger');
        return false;
      }
      selectedIds.value = selectedIds.value.filter((id) => !idSet.has(id));
      if (deltas.length > 0 || action === 'delete' || action === 'archive' || action === 'move') {
        refreshCountsInBackground();
      }
      return true;
    } catch {
      items.value = prev;
      applyUnreadDeltas(deltas.map((d) => ({ ...d, delta: -d.delta })));
      toast.show(i18n.inbox.rollbackToast, 'danger');
      return false;
    }
  }

  return {
    items,
    nextCursor,
    loading,
    loadingMore,
    loadMoreError,
    error,
    activeId,
    activeSelectionSource,
    selectedIds,
    lastParams,
    pendingNewCount,
    isScrolledDown,
    latestOtp,
    fetchList,
    refreshCurrent,
    loadMore,
    setActive,
    toggleSelect,
    selectAllLoaded,
    clearSelection,
    patchOptimistic,
    batchOptimistic,
    applyNewMessage,
    applyMessageUpdated,
    applyMessageDeleted,
    clearPendingNew,
    fetchLatestOtp,
    dismissLatestOtp,
    getCachedDetail,
    setCachedDetail,
    prefetchAdjacent,
    cancelAdjacentPrefetch,
  };
});
