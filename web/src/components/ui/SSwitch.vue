<script setup lang="ts">
withDefaults(
  defineProps<{
    modelValue: boolean;
    label?: string;
    disabled?: boolean;
  }>(),
  {
    label: undefined,
    disabled: false,
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: boolean];
}>();

function onChange(event: Event): void {
  emit('update:modelValue', (event.target as HTMLInputElement).checked);
}
</script>

<template>
  <label class="s-switch">
    <input
      type="checkbox"
      role="switch"
      :aria-label="label"
      :aria-checked="modelValue ? 'true' : 'false'"
      :checked="modelValue"
      :disabled="disabled"
      @change="onChange"
    />
    <span class="s-switch__track" />
  </label>
</template>

<style scoped>
.s-switch {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  min-width: var(--touch-target);
  min-height: var(--touch-target);
  flex-shrink: 0;
}

.s-switch input {
  position: absolute;
  opacity: 0;
  width: 1px;
  height: 1px;
}

.s-switch__track {
  width: 42px;
  height: 24px;
  border-radius: var(--radius-full);
  background: var(--color-border-strong);
  position: relative;
  transition: background var(--duration-normal) var(--ease-standard);
}

.s-switch__track::after {
  content: '';
  position: absolute;
  top: 2px;
  left: 2px;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: #ffffff;
  box-shadow: var(--shadow-xs);
  transition: transform var(--duration-normal) var(--ease-standard);
}

.s-switch input:checked + .s-switch__track {
  background: var(--color-brand);
}

.s-switch input:checked + .s-switch__track::after {
  transform: translateX(18px);
}

.s-switch input:focus-visible + .s-switch__track {
  box-shadow: var(--shadow-focus);
}
</style>
