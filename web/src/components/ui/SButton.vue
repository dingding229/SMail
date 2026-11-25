<script setup lang="ts">
withDefaults(
  defineProps<{
    variant?: 'primary' | 'secondary' | 'ghost' | 'danger' | 'danger-soft';
    size?: 'sm' | 'md' | 'lg';
    type?: 'button' | 'submit' | 'reset';
    block?: boolean;
    loading?: boolean;
    disabled?: boolean;
  }>(),
  {
    variant: 'secondary',
    size: 'md',
    type: 'button',
    block: false,
    loading: false,
    disabled: false,
  },
);
</script>

<template>
  <button
    :type="type"
    :disabled="disabled || loading"
    :class="['s-btn', `s-btn--${variant}`, `s-btn--${size}`, { 's-btn--block': block }]"
  >
    <span v-if="loading" class="s-btn__spinner" aria-hidden="true" />
    <slot />
  </button>
</template>

<style scoped>
.s-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-height: 36px;
  padding: 0 14px;
  border-radius: var(--radius-md);
  font-size: var(--text-base);
  font-weight: var(--weight-medium);
  line-height: 1;
  white-space: nowrap;
  border: 1px solid transparent;
  transition:
    background var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard),
    box-shadow var(--duration-fast) var(--ease-standard);
}

.s-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  border-color: var(--color-border-focus);
}

.s-btn--sm {
  min-height: 32px;
  padding: 0 11px;
  font-size: var(--text-sm);
  border-radius: var(--radius-sm);
}

.s-btn--lg {
  min-height: 44px;
  padding: 0 20px;
  font-size: var(--text-md);
}

.s-btn--block {
  width: 100%;
}

.s-btn--primary {
  background: var(--color-brand);
  color: var(--color-on-brand);
  box-shadow: var(--shadow-xs);
}

.s-btn--primary:hover:not(:disabled) {
  background: var(--color-brand-hover);
}

.s-btn--primary:active:not(:disabled) {
  background: var(--color-brand-active);
}

.s-btn--secondary {
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  border-color: var(--color-border-default);
  box-shadow: var(--shadow-xs);
}

.s-btn--secondary:hover:not(:disabled) {
  background: var(--color-bg-hover);
  border-color: var(--color-border-strong);
}

.s-btn--ghost {
  background: transparent;
  color: var(--color-text-secondary);
}

.s-btn--ghost:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.s-btn--danger {
  background: var(--color-danger);
  color: #ffffff;
}

.s-btn--danger:hover:not(:disabled) {
  background: var(--color-danger-hover);
}

.s-btn--danger-soft {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  border-color: var(--color-danger-border);
}

.s-btn--danger-soft:hover:not(:disabled) {
  background: var(--color-danger);
  color: #ffffff;
  border-color: var(--color-danger);
}

.s-btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.s-btn__spinner {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  border: 2px solid currentColor;
  border-right-color: transparent;
  animation: s-spin 0.7s linear infinite;
}

@keyframes s-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 767px) {
  .s-btn,
  .s-btn--sm {
    min-height: var(--touch-target);
    min-width: var(--touch-target);
  }
}
</style>
