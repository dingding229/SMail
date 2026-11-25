<script setup lang="ts">
export interface SelectOption {
  label: string;
  value: string;
}

withDefaults(
  defineProps<{
    modelValue: string;
    options: SelectOption[];
    id?: string;
    label?: string;
    disabled?: boolean;
  }>(),
  {
    id: undefined,
    label: undefined,
    disabled: false,
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: string];
}>();

function onChange(event: Event): void {
  emit('update:modelValue', (event.target as HTMLSelectElement).value);
}
</script>

<template>
  <div class="s-select-field">
    <label v-if="label" :for="id" class="s-select-label">{{ label }}</label>
    <select :id="id" :value="modelValue" :disabled="disabled" class="s-select" @change="onChange">
      <option v-for="opt in options" :key="opt.value" :value="opt.value">
        {{ opt.label }}
      </option>
    </select>
  </div>
</template>

<style scoped>
.s-select-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.s-select-label {
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
  color: var(--color-text-primary);
}

.s-select {
  width: 100%;
  height: 40px;
  padding: 0 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  font-size: var(--text-base);
}

.s-select:focus {
  outline: none;
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

@media (max-width: 767px) {
  .s-select {
    min-height: var(--touch-target);
  }
}
</style>
