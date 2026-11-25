import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { accountsApi, type Account, type AccountInput, type AccountPatch } from '@/api/client';

export const ACCOUNT_COLOR_PALETTE = [
  '#2563EB',
  '#059669',
  '#EA580C',
  '#7C3AED',
  '#E11D48',
  '#0D9488',
  '#D97706',
  '#4F46E5',
  '#C026D3',
  '#65A30D',
] as const;

export const useAccountsStore = defineStore('accounts', () => {
  const items = ref<Account[]>([]);
  const loading = ref(false);
  const loaded = ref(false);
  let inFlight: Promise<void> | null = null;

  const byId = computed(() => {
    const map = new Map<string, Account>();
    for (const acc of items.value) {
      map.set(acc.id, acc);
    }
    return map;
  });

  async function fetchAccounts(force = false): Promise<void> {
    if (inFlight && !force) return inFlight;
    if (loaded.value && !force) return;
    loading.value = true;
    const req = (async () => {
      try {
        const list = await accountsApi.list();
        items.value = Array.isArray(list) ? list : [];
        loaded.value = true;
      } catch {
        // 账户列表拉取失败时不阻塞外框渲染
      } finally {
        loading.value = false;
        inFlight = null;
      }
    })();
    inFlight = req;
    return req;
  }

  async function createAccount(input: AccountInput): Promise<Account> {
    const created = await accountsApi.create(input);
    items.value = [...items.value, created];
    return created;
  }

  async function updateAccount(id: string, patch: AccountPatch): Promise<Account> {
    const updated = await accountsApi.update(id, patch);
    items.value = items.value.map((a) => (a.id === id ? updated : a));
    return updated;
  }

  async function deleteAccount(id: string): Promise<void> {
    await accountsApi.remove(id);
    items.value = items.value.filter((a) => a.id !== id);
  }

  async function syncAccount(id: string): Promise<void> {
    await accountsApi.sync(id);
  }

  function adjustUnread(accountId: string, delta: number): void {
    if (delta === 0) return;
    const acc = items.value.find((a) => a.id === accountId);
    if (acc) {
      acc.unreadCount = Math.max(0, (acc.unreadCount ?? 0) + delta);
    }
  }

  function setUnreadCount(accountId: string, count: number): void {
    const acc = items.value.find((a) => a.id === accountId);
    if (acc) {
      acc.unreadCount = Math.max(0, count);
    }
  }

  function updateAccountStatus(
    accountId: string,
    status: Account['status'],
    lastError: string | null,
  ): void {
    const acc = items.value.find((a) => a.id === accountId);
    if (acc) {
      acc.status = status;
      acc.lastError = lastError;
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
    byId,
    fetchAccounts,
    createAccount,
    updateAccount,
    deleteAccount,
    syncAccount,
    adjustUnread,
    setUnreadCount,
    updateAccountStatus,
    reset,
  };
});
