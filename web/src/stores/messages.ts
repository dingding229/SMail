import { defineStore } from 'pinia';
import { ref } from 'vue';
import {
  ApiError,
  messagesApi,
  type BatchAction,
  type FolderRole,
  type LatestOtp,
  type MessageListParams,
  type MessageSummary,
} from '@/api/client';
import { messages as i18n } from '@/i18n/zh-CN';
import { createOtpDismissTracker, getOtpCountdown } from '@/utils/otp';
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
  const error = ref<string | null>(null);
  const activeId = ref<string | null>(null);
  const selectedIds = ref<string[]>([]);
  const lastParams = ref<MessageListParams>({});
  const pendingNewCount = ref(0);
  const isScrolledDown = ref(false);
  const latestOtp = ref<LatestOtp | null>(null);
  const otpDismiss = createOtpDismissTracker();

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

  async function fetchList(params: MessageListParams = {}): Promise<void> {
    const prefs = usePreferencesStore();
    lastParams.value = { ...params };
    loading.value = true;
    error.value = null;
    pendingNewCount.value = 0;
    try {
      const res = await messagesApi.list({
        ...params,
        limit: params.limit ?? prefs.pageSize ?? 50,
      });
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

  async function refreshCurrent(): Promise<void> {
    await fetchList(lastParams.value);
  }

  function applyNewMessage(msg: MessageSummary, folderRole?: FolderRole): void {
    syncLatestOtpFromMessage(msg);
    if (!matchesListParams(msg, lastParams.value, folderRole)) return;
    if (items.value.some((m) => m.id === msg.id)) return;
    items.value = [msg, ...items.value];
    if (!activeId.value) {
      activeId.value = msg.id;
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
  }

  function applyMessageDeleted(id: string): void {
    if (latestOtp.value?.messageId === id) {
      latestOtp.value = null;
    }
    if (!items.value.some((m) => m.id === id)) return;
    items.value = items.value.filter((m) => m.id !== id);
    selectedIds.value = selectedIds.value.filter((x) => x !== id);
    if (activeId.value === id) {
      activeId.value = items.value[0]?.id ?? null;
    }
  }

  function clearPendingNew(): void {
    pendingNewCount.value = 0;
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
        items.value = items.value.filter((m) => m.id !== id);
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
      items.value = items.value.filter((m) => !idSet.has(m.id));
      if (latestOtp.value && idSet.has(latestOtp.value.messageId)) {
        latestOtp.value = null;
      }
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
    error,
    activeId,
    selectedIds,
    lastParams,
    pendingNewCount,
    isScrolledDown,
    latestOtp,
    fetchList,
    refreshCurrent,
    loadMore,
    toggleSelect,
    clearSelection,
    patchOptimistic,
    batchOptimistic,
    applyNewMessage,
    applyMessageUpdated,
    applyMessageDeleted,
    clearPendingNew,
    fetchLatestOtp,
    dismissLatestOtp,
  };
});
