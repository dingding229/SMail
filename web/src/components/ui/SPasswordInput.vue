<script setup lang="ts">
import { ref } from 'vue';
import { messages } from '@/i18n/zh-CN';
import SIcon from './SIcon.vue';
import SIconButton from './SIconButton.vue';

withDefaults(
  defineProps<{
    modelValue: string;
    id?: string;
    label?: string;
    placeholder?: string;
    hint?: string;
    error?: string;
    disabled?: boolean;
    required?: boolean;
    autocomplete?: string;
  }>(),
  {
    id: undefined,
    label: undefined,
    placeholder: '',
    hint: undefined,
    error: undefined,
    disabled: false,
    required: false,
    autocomplete: 'current-password',
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: string];
}>();

const visible = ref(false);

function onInput(event: Event): void {
  emit('update:modelValue', (event.target as HTMLInputElement).value);
}
</script>

<template>
  <div class="s-field">
    <label v-if="label" :for="id" class="s-field__label">{{ label }}</label>
    <div class="s-pwd-wrap">
      <input
        :id="id"
        :type="visible ? 'text' : 'password'"
        :value="modelValue"
        :placeholder="placeholder"
        :disabled="disabled"
        :required="required"
        :autocomplete="autocomplete"
        :aria-invalid="Boolean(error)"
        :aria-describedby="error && id ? `${id}-error` : undefined"
        :class="['s-pwd-input', { 'is-error': Boolean(error) }]"
        @input="onInput"
      />
      <SIconButton
        class="s-pwd-toggle"
        :label="visible ? messages.common.hidePassword : messages.common.showPassword"
        @click="visible = !visible"
      >
        <SIcon :name="visible ? 'eye-off' : 'eye'" :size="16" />
      </SIconButton>
    </div>
    <p v-if="error" :id="id ? `${id}-error` : undefined" class="s-field__error" role="alert">
      {{ error }}
    </p>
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
}

.s-pwd-wrap {
  position: relative;
  display: flex;
  align-items: center;
}

.s-pwd-input {
  width: 100%;
  height: 40px;
  padding: 0 46px 0 12px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  font-size: var(--text-base);
  transition:
    border-color var(--duration-fast) var(--ease-standard),
    box-shadow var(--duration-fast) var(--ease-standard);
}

.s-pwd-input::placeholder {
  color: var(--color-text-tertiary);
}

.s-pwd-input:focus {
  outline: none;
  border-color: var(--color-border-focus);
  box-shadow: var(--shadow-focus);
}

.s-pwd-input.is-error {
  border-color: var(--color-danger);
}

.s-pwd-toggle {
  position: absolute;
  right: 2px;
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
  .s-pwd-input {
    min-height: var(--touch-target);
  }
}
</style>
