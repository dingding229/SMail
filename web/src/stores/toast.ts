import { defineStore } from 'pinia';
import { ref } from 'vue';

export type ToastType = 'info' | 'success' | 'warning' | 'danger';

export interface ToastItem {
  id: number;
  message: string;
  type: ToastType;
  actionLabel?: string;
  onAction?: () => void;
}

export interface ToastOptions {
  actionLabel?: string;
  onAction?: () => void;
}

export const useToastStore = defineStore('toast', () => {
  const items = ref<ToastItem[]>([]);
  let nextId = 1;

  function show(
    message: string,
    type: ToastType = 'info',
    durationMs = 3200,
    options?: ToastOptions,
  ): number {
    const id = nextId++;
    items.value.push({
      id,
      message,
      type,
      actionLabel: options?.actionLabel,
      onAction: options?.onAction,
    });
    window.setTimeout(() => {
      remove(id);
    }, durationMs);
    return id;
  }

  function remove(id: number): void {
    items.value = items.value.filter((item) => item.id !== id);
  }

  return { items, show, remove };
});
