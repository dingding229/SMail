<script setup lang="ts">
withDefaults(
  defineProps<{
    modelValue: string;
    id?: string;
    label?: string;
    type?: string;
    placeholder?: string;
    hint?: string;
    error?: string;
    disabled?: boolean;
    required?: boolean;
    autocomplete?: string;
    inputmode?: 'text' | 'numeric' | 'email' | 'search' | 'url';
    maxlength?: number;
    mono?: boolean;
  }>(),
  {
    id: undefined,
    label: undefined,
    type: 'text',
    placeholder: '',
    hint: undefined,
    error: undefined,
    disabled: false,
    required: false,
    autocomplete: undefined,
    inputmode: undefined,
    maxlength: undefined,
    mono: false,
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: string];
}>();

function onInput(event: Event): void {
  emit('update:modelValue', (event.target as HTMLInputElement).value);
}
</script>

<template>
  <div class="s-field">
    <label v-if="label" :for="id" class="s-field__label">
      <span>{{ label }}</span>
      <slot name="label-extra" />
    </label>
    <input
      :id="id"
      :type="type"
      :value="modelValue"
      :placeholder="placeholder"
      :disabled="disabled"
      :required="required"
      :autocomplete="autocomplete"
      :inputmode="inputmode"
      :maxlength="maxlength"
      :aria-invalid="Boolean(error)"
      :class="['s-input', { 'is-error': Boolean(error), mono }]"
      @input="onInput"
    />
    <p v-if="error" class="s-field__error" role="alert">{{ error }}</p>
    <p v-else-if="hint" class="s-field__hint">{{ hint }}</p>
  </div>
</template>

<style scoped>
.s-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.s-field__label {
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
  color: var(--color-text-primary);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.s-input {
  width: 100%;
  height: 40px;
  padding: 0 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  font-size: var(--text-base);
  transition:
    border-color var(--duration-fast) var(--ease-standard),
    box-shadow var(--duration-fast) var(--ease-standard);
}

.s-input::placeholder {
  color: var(--color-text-tertiary);
}

.s-input:focus {
  outline: none;
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.s-input.is-error {
  border-color: var(--color-danger);
}

.s-input:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.s-field__hint {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.s-field__error {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-danger-text);
}

@media (max-width: 767px) {
  .s-input {
    min-height: var(--touch-target);
  }
}
</style>
