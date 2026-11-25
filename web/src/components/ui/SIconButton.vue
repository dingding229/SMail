<script setup lang="ts">
withDefaults(
  defineProps<{
    label: string;
    active?: boolean;
    disabled?: boolean;
    type?: 'button' | 'submit' | 'reset';
  }>(),
  {
    active: false,
    disabled: false,
    type: 'button',
  },
);
</script>

<template>
  <button
    :type="type"
    :aria-label="label"
    :title="label"
    :disabled="disabled"
    :class="['s-icon-btn', { 'is-active': active }]"
  >
    <slot />
  </button>
</template>

<style scoped>
.s-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  border-radius: var(--radius-md);
  color: var(--color-text-secondary);
  border: 1px solid transparent;
  flex-shrink: 0;
  transition:
    background var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.s-icon-btn:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.s-icon-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  border-color: var(--color-border-focus);
}

.s-icon-btn.is-active {
  background: var(--color-brand-soft);
  color: var(--color-brand-text);
}

.s-icon-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

@media (max-width: 767px) {
  .s-icon-btn {
    min-width: var(--touch-target);
    min-height: var(--touch-target);
  }
}
</style>
