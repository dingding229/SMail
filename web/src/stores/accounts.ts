import { defineStore } from 'pinia';
import { ref } from 'vue';
import { accountsApi, type Account } from '@/api/client';

export const useAccountsStore = defineStore('accounts', () => {
  const items = ref<Account[]>([]);
  const loading = ref(false);
  const loaded = ref(false);

  async function fetchAccounts(force = false): Promise<void> {
    if (loading.value || (loaded.value && !force)) return;
    loading.value = true;
    try {
      const list = await accountsApi.list();
      items.value = Array.isArray(list) ? list : [];
      loaded.value = true;
    } catch {
      // 账户列表拉取失败时不阻塞外框渲染
    } finally {
      loading.value = false;
    }
  }

  function reset(): void {
    items.value = [];
    loaded.value = false;
  }

  return { items, loading, loaded, fetchAccounts, reset };
});
