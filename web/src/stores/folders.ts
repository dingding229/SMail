import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { foldersApi, type Folder } from '@/api/client';

export const useFoldersStore = defineStore('folders', () => {
  const items = ref<Folder[]>([]);
  const loading = ref(false);
  const loaded = ref(false);

  const byAccount = computed(() => {
    const map = new Map<string, Folder[]>();
    for (const folder of items.value) {
      const list = map.get(folder.accountId) ?? [];
      list.push(folder);
      map.set(folder.accountId, list);
    }
    return map;
  });

  const unifiedInboxUnread = computed(() =>
    items.value.filter((f) => f.role === 'inbox').reduce((sum, f) => sum + (f.unreadCount ?? 0), 0),
  );

  async function fetchFolders(force = false): Promise<void> {
    if (loading.value || (loaded.value && !force)) return;
    loading.value = true;
    try {
      const list = await foldersApi.list();
      items.value = Array.isArray(list) ? list : [];
      loaded.value = true;
    } catch {
      // T-13 未合入前 /folders 可能返回 404，静默降级不阻塞外框
    } finally {
      loading.value = false;
    }
  }

  function adjustUnread(folderId: string, delta: number): void {
    if (delta === 0) return;
    const folder = items.value.find((f) => f.id === folderId);
    if (folder) {
      folder.unreadCount = Math.max(0, (folder.unreadCount ?? 0) + delta);
    }
  }

  function upsertFolder(folder: Folder): void {
    const idx = items.value.findIndex((f) => f.id === folder.id);
    if (idx >= 0) {
      items.value = items.value.map((f, i) => (i === idx ? { ...f, ...folder } : f));
    } else {
      items.value = [...items.value, folder];
    }
  }

  function reset(): void {
    items.value = [];
    loaded.value = false;
  }

  return {
    items,
    loading,
    loaded,
    byAccount,
    unifiedInboxUnread,
    fetchFolders,
    adjustUnread,
    upsertFolder,
    reset,
  };
});
