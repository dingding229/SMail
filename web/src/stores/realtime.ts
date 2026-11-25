import { defineStore } from 'pinia';
import { ref } from 'vue';
import { createSseManager, type SseSyncProgressEvent } from '@/utils/sse';
import { useAccountsStore } from './accounts';
import { useFoldersStore } from './folders';
import { useMessagesStore } from './messages';

export const useRealtimeStore = defineStore('realtime', () => {
  const syncProgress = ref<Record<string, SseSyncProgressEvent>>({});
  let manager: ReturnType<typeof createSseManager> | null = null;
  let visibilityBound = false;

  function onVisibilityChange(): void {
    manager?.handleVisibilityChange(document.hidden);
  }

  function refreshAll(): void {
    const accountsStore = useAccountsStore();
    const foldersStore = useFoldersStore();
    const messagesStore = useMessagesStore();
    void accountsStore.fetchAccounts(true);
    void foldersStore.fetchFolders(true);
    void messagesStore.refreshCurrent();
  }

  function ensureManager() {
    if (manager) return manager;
    manager = createSseManager({
      onMessageNew: (msg) => {
        const foldersStore = useFoldersStore();
        const messagesStore = useMessagesStore();
        const folder = foldersStore.items.find((f) => f.id === msg.folderId);
        messagesStore.applyNewMessage(msg, folder?.role);
      },
      onMessageUpdated: ({ id, flags }) => {
        const messagesStore = useMessagesStore();
        messagesStore.applyMessageUpdated(id, flags);
      },
      onMessageDeleted: ({ id }) => {
        const messagesStore = useMessagesStore();
        messagesStore.applyMessageDeleted(id);
      },
      onFolderUpdated: (folder) => {
        const foldersStore = useFoldersStore();
        const accountsStore = useAccountsStore();
        foldersStore.upsertFolder(folder);
        const inboxUnread = foldersStore.items
          .filter((f) => f.accountId === folder.accountId && f.role === 'inbox')
          .reduce((sum, f) => sum + (f.unreadCount ?? 0), 0);
        accountsStore.setUnreadCount(folder.accountId, inboxUnread);
      },
      onAccountStatus: ({ id, status, lastError }) => {
        const accountsStore = useAccountsStore();
        accountsStore.updateAccountStatus(id, status, lastError);
        if (status !== 'syncing') {
          const next = { ...syncProgress.value };
          delete next[id];
          syncProgress.value = next;
        }
      },
      onSyncProgress: (ev) => {
        if (ev.total > 0 && ev.done >= ev.total) {
          const next = { ...syncProgress.value };
          delete next[ev.accountId];
          syncProgress.value = next;
        } else {
          syncProgress.value = {
            ...syncProgress.value,
            [ev.accountId]: ev,
          };
        }
      },
      onReset: () => {
        refreshAll();
      },
      onReconnectRefresh: () => {
        refreshAll();
      },
    });
    return manager;
  }

  function start(): void {
    if (typeof window === 'undefined' || typeof EventSource === 'undefined') return;
    ensureManager().start();
    if (!visibilityBound) {
      document.addEventListener('visibilitychange', onVisibilityChange);
      visibilityBound = true;
    }
  }

  function stop(): void {
    manager?.stop();
    syncProgress.value = {};
    if (visibilityBound && typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', onVisibilityChange);
      visibilityBound = false;
    }
  }

  return {
    syncProgress,
    start,
    stop,
  };
});
