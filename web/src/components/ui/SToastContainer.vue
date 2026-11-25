<script setup lang="ts">
import { useToastStore } from '@/stores/toast';
import SIcon from './SIcon.vue';

const toastStore = useToastStore();
</script>

<template>
  <Teleport to="body">
    <div v-if="toastStore.items.length" class="s-toast-container" aria-live="polite">
      <div
        v-for="item in toastStore.items"
        :key="item.id"
        :class="['s-toast', `s-toast--${item.type}`]"
      >
        <SIcon :name="item.type === 'danger' ? 'alert' : 'check'" :size="16" />
        <span class="s-toast__text">{{ item.message }}</span>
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

.s-toast--danger {
  border-color: var(--color-danger-border);
  color: var(--color-danger-text);
}

.s-toast__text {
  color: var(--color-text-primary);
}

@media (max-width: 767px) {
  .s-toast-container {
    left: 16px;
    right: 16px;
    bottom: calc(var(--bottombar-height) + env(safe-area-inset-bottom, 0px) + 12px);
  }
}
</style>
