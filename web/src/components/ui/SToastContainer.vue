<script setup lang="ts">
import { useToastStore, type ToastItem } from '@/stores/toast';
import SIcon from './SIcon.vue';

const toastStore = useToastStore();

function triggerAction(item: ToastItem): void {
  item.onAction?.();
  toastStore.remove(item.id);
}
</script>

<template>
  <Teleport to="body">
    <div v-if="toastStore.items.length" class="s-toast-container" aria-live="polite">
      <div
        v-for="item in toastStore.items"
        :key="item.id"
        :class="['s-toast', `s-toast--${item.type}`]"
      >
        <SIcon
          :name="item.type === 'danger' || item.type === 'warning' ? 'alert' : 'check'"
          :size="16"
        />
        <span class="s-toast__text">{{ item.message }}</span>
        <button
          v-if="item.actionLabel"
          type="button"
          class="s-toast__action"
          @click="triggerAction(item)"
        >
          {{ item.actionLabel }}
        </button>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.s-toast-container {
  position: fixed;
  right: 20px;
  bottom: 20px;
  z-index: var(--z-toast);
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-width: calc(100vw - 32px);
  pointer-events: none;
}

.s-toast {
  pointer-events: auto;
  background: var(--color-bg-surface-elevated);
  color: var(--color-text-primary);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-lg);
  padding: 11px 14px;
  font-size: var(--text-sm);
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 240px;
}

.s-toast--success {
  border-color: var(--color-success-border);
  color: var(--color-success-text);
}

.s-toast--warning {
  border-color: var(--color-warning-border);
  color: var(--color-warning-text);
}

.s-toast--danger {
  border-color: var(--color-danger-border);
  color: var(--color-danger-text);
}

.s-toast__text {
  color: var(--color-text-primary);
  flex: 1;
}

.s-toast__action {
  color: var(--color-brand-text);
  font-weight: var(--weight-semibold);
  padding: 4px 8px;
  border-radius: var(--radius-sm);
  white-space: nowrap;
}

.s-toast__action:hover {
  background: var(--color-brand-soft);
}

@media (max-width: 767px) {
  .s-toast-container {
    left: 16px;
    right: 16px;
    bottom: calc(var(--bottombar-height) + env(safe-area-inset-bottom, 0px) + 12px);
  }
}
</style>
