<script setup lang="ts">
withDefaults(
  defineProps<{
    active?: boolean;
    removable?: boolean;
    removeLabel?: string;
  }>(),
  {
    active: false,
    removable: false,
    removeLabel: '移除',
  },
);

const emit = defineEmits<{
  click: [];
  remove: [];
}>();
</script>

<template>
  <span :class="['s-chip', { 'is-active': active }]" @click="emit('click')">
    <span class="s-chip__label"><slot /></span>
    <button
      v-if="removable"
      type="button"
      class="s-chip__remove"
      :aria-label="removeLabel"
      @click.stop="emit('remove')"
    >
      ×
    </button>
  </span>
</template>

<style scoped>
.s-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 28px;
  padding: 0 10px;
  border-radius: var(--radius-full);
  background: var(--color-bg-hover);
  border: 1px solid transparent;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  cursor: pointer;
}

.s-chip.is-active {
  background: var(--color-brand-soft);
  border-color: var(--color-brand-border);
  color: var(--color-brand-text);
}

.s-chip__label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.s-chip__remove {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

@media (max-width: 767px) {
  .s-chip {
    min-height: var(--touch-target);
    padding: 0 12px;
  }
}
</style>
