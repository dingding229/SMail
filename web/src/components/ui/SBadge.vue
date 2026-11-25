<script setup lang="ts">
withDefaults(
  defineProps<{
    variant?: 'neutral' | 'brand' | 'success' | 'warning' | 'danger' | 'info' | 'account';
    dotColor?: string;
  }>(),
  {
    variant: 'neutral',
    dotColor: undefined,
  },
);
</script>

<template>
  <span :class="['s-badge', `s-badge--${variant}`]">
    <span
      v-if="dotColor"
      class="s-badge__dot"
      :style="{ background: dotColor }"
      aria-hidden="true"
    />
    <slot />
  </span>
</template>

<style scoped>
.s-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 8px;
  border-radius: var(--radius-full);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  line-height: 1.4;
  white-space: nowrap;
}

.s-badge--neutral {
  background: var(--color-bg-hover);
  color: var(--color-text-secondary);
}

.s-badge--brand {
  background: var(--color-brand-soft);
  color: var(--color-brand-text);
}

.s-badge--success {
  background: var(--color-success-soft);
  color: var(--color-success-text);
  border: 1px solid var(--color-success-border);
}

.s-badge--warning {
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  border: 1px solid var(--color-warning-border);
}

.s-badge--danger {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  border: 1px solid var(--color-danger-border);
}

.s-badge--info {
  background: var(--color-info-soft);
  color: var(--color-info-text);
  border: 1px solid var(--color-info-border);
}

.s-badge--account {
  padding: 1px 7px;
  border-radius: var(--radius-xs);
  font-size: 11px;
  background: var(--color-bg-hover);
  color: var(--color-text-secondary);
  border: 1px solid var(--color-border-subtle);
}

.s-badge__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}
</style>
