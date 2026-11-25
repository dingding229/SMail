<script setup lang="ts" generic="T extends string">
export interface SegmentedOption<V extends string = string> {
  label: string;
  value: V;
}

defineProps<{
  modelValue: T;
  options: SegmentedOption<T>[];
  ariaLabel?: string;
}>();

const emit = defineEmits<{
  'update:modelValue': [value: T];
}>();
</script>

<template>
  <div class="s-segmented" role="group" :aria-label="ariaLabel">
    <button
      v-for="opt in options"
      :key="opt.value"
      type="button"
      :aria-pressed="modelValue === opt.value"
      :class="['s-segmented__btn', { 'is-active': modelValue === opt.value }]"
      @click="emit('update:modelValue', opt.value)"
    >
      {{ opt.label }}
    </button>
  </div>
</template>

<style scoped>
.s-segmented {
  display: inline-flex;
  background: var(--color-bg-surface-subtle);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  padding: 3px;
  gap: 2px;
  flex-shrink: 0;
}

.s-segmented__btn {
  min-height: 32px;
  padding: 0 12px;
  border-radius: var(--radius-sm);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  color: var(--color-text-secondary);
  white-space: nowrap;
  transition:
    background var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.s-segmented__btn:hover:not(.is-active) {
  color: var(--color-text-primary);
}

.s-segmented__btn.is-active {
  background: var(--color-brand);
  color: var(--color-on-brand);
}

.s-segmented__btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

@media (max-width: 767px) {
  .s-segmented__btn {
    min-height: var(--touch-target);
  }
}
</style>
